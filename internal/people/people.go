// Package people is who may use the panel and what each person may do:
// CirrusUX accounts, their roles, and the sign-in rules. It keeps them in
// one file on the gateway. It decides nothing about requests itself: the
// gateway asks an Access before every one.
package people

import (
	"errors"
	"fmt"
	"net/mail"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Roles, least first.
const (
	Viewer = "viewer"
	Member = "member"
	Admin  = "admin"
	Owner  = "owner"
)

var Roles = []string{Viewer, Member, Admin, Owner}

// Areas of the panel a person can be given, and the levels of each, least
// first. Managing people isn't one: only owners do that.
const (
	Apps     = "apps"
	Files    = "files"
	Code     = "code"
	Server   = "server"
	Terminal = "terminal"
)

const (
	None    = "none"
	Open    = "open"    // apps: open them
	Use     = "use"     // apps: start and stop them too
	Look    = "look"    // see it, change nothing
	Own     = "own"     // files: the chosen folders. code: the repositories they made
	All     = "all"     // everything there is in the area
	Allowed = "allowed" // terminal
)

var Areas = []string{Apps, Files, Code, Server, Terminal}

var Levels = map[string][]string{
	Apps:     {None, Open, Use, All},
	Files:    {None, Look, Own, All},
	Code:     {None, Look, Own, All},
	Server:   {None, Look, All},
	Terminal: {None, Allowed},
}

// Perms is a level for each area.
type Perms map[string]string

// Starts is what each role starts with.
var Starts = map[string]Perms{
	Viewer: {Apps: Open, Files: None, Code: Look, Server: Look, Terminal: None},
	Member: {Apps: Use, Files: Own, Code: Own, Server: Look, Terminal: None},
	Admin:  {Apps: All, Files: All, Code: All, Server: All, Terminal: Allowed},
	Owner:  {Apps: All, Files: All, Code: All, Server: All, Terminal: Allowed},
}

func (p Perms) check() error {
	for area, level := range p {
		if !slices.Contains(Levels[area], level) {
			return fmt.Errorf("%q isn't something %q can be set to", level, area)
		}
	}
	return nil
}

// Folder is one folder of a person whose files level is Own.
type Folder struct {
	Path   string `json:"path"`
	Change bool   `json:"change"` // or only read
}

// Person is one account.
type Person struct {
	// ID is the name they sign in with. It never changes: everything they
	// do is written down under it.
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	// Perms holds only what differs from the role.
	Perms   Perms    `json:"perms,omitempty"`
	Folders []Folder `json:"folders,omitempty"`
	// Tailscale is the login the front end gives for them (Tailscale, or a
	// reverse proxy's own sign-in).
	Tailscale string `json:"tailscale,omitempty"`
	// FromConfig: the login came from CIRRUS_ALLOWED_USERS, and goes with it.
	FromConfig bool `json:"fromConfig,omitempty"`
	// Password is a hash (the gateway makes and checks it).
	Password   string     `json:"password,omitempty"`
	MustChange bool       `json:"mustChange,omitempty"`
	TOTP       *TOTP      `json:"totp,omitempty"`
	Invite     *Invite    `json:"invite,omitempty"`
	Off        bool       `json:"off,omitempty"`
	Locked     bool       `json:"locked,omitempty"` // after wrong tries
	Ends       *time.Time `json:"ends,omitempty"`
	Created    time.Time  `json:"created"`
	LastSeen   *time.Time `json:"lastSeen,omitempty"`
}

// Invite is a link that lets its holder choose this person's password, once.
type Invite struct {
	Hash    string    `json:"hash"`
	Expires time.Time `json:"expires"`
}

// Rules are the sign-in rules, for everyone.
type Rules struct {
	Tailscale bool `json:"tailscale"` // the front end's sign-in is accepted
	Password  bool `json:"password"`
	// TwoStep is who must add a code to their password: everyone, admins
	// (and owners) or optional.
	TwoStep string `json:"twoStep"`
	// Where a password works: home (the local network) or tailnet (that too).
	Where string `json:"where"`
	// Wrong is what follows five wrong tries: 5min, 1h or lock.
	Wrong string `json:"wrong"`
	// StayHours is how long a trusted device stays signed in.
	StayHours int `json:"stayHours"`
	// AskNew: someone unknown to the panel can ask to be let in.
	AskNew bool `json:"askNew"`
}

var DefaultRules = Rules{Tailscale: true, Password: true, TwoStep: "everyone", Where: "tailnet", Wrong: "5min", StayHours: 168, AskNew: true}

func (r Rules) check() error {
	switch {
	case !slices.Contains([]string{"everyone", "admins", "optional"}, r.TwoStep):
		return errors.New("a code can be asked of everyone, of owners and admins, or be optional")
	case !slices.Contains([]string{"home", "tailnet"}, r.Where):
		return errors.New("a password works on the home network, or there and on the tailnet")
	case !slices.Contains([]string{"5min", "1h", "lock"}, r.Wrong):
		return errors.New("five wrong tries lead to a 5 minute wait, a 1 hour wait or a lock")
	case !slices.Contains([]int{12, 168, 720}, r.StayHours):
		return errors.New("a trusted device stays signed in for 12 hours, 7 days or 30 days")
	}
	return nil
}

// NeedsCode reports whether the rules ask this role for a second step.
func (r Rules) NeedsCode(role string) bool {
	return r.TwoStep == "everyone" || r.TwoStep == "admins" && (role == Admin || role == Owner)
}

// Request is someone the front end knows and the panel doesn't, asking in.
type Request struct {
	Login string    `json:"login"`
	Name  string    `json:"name,omitempty"`
	At    time.Time `json:"at"`
}

// idRe takes an e-mail address too: accounts made from CIRRUS_ALLOWED_USERS
// keep the login they had, so their tokens and history stay theirs.
var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{0,99}$`)

// NewIDRe is the stricter form of a name chosen in the panel.
var NewIDRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func line(s string, longest int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= longest && !strings.ContainsFunc(s, unicode.IsControl)
}

func (p *Person) check() error {
	switch {
	case !idRe.MatchString(p.ID):
		return errors.New("a sign-in name is lower-case letters and digits, up to 32")
	case !line(p.Name, 80):
		return errors.New("a name is one line of up to 80 characters")
	case !slices.Contains(Roles, p.Role):
		return errors.New("pick a role")
	case !line(p.Tailscale, 200) || strings.ContainsAny(p.Tailscale, " \t") || p.Tailscale != strings.ToLower(p.Tailscale):
		return errors.New("a login is one word, such as sam@example.com")
	case len(p.Folders) > 50:
		return errors.New("up to 50 folders")
	case p.Role == Owner && len(p.Perms) > 0:
		return errors.New("an owner always has everything")
	case p.Role == Owner && p.Ends != nil:
		return errors.New("an owner's account can't end on a date")
	}
	for _, f := range p.Folders {
		if !filepath.IsAbs(f.Path) || filepath.Clean(f.Path) != f.Path || f.Path == "/" || !line(f.Path, 1024) {
			return fmt.Errorf("%q isn't a folder's full path", f.Path)
		}
	}
	return p.Perms.check()
}

// Active reports whether the account works at all.
func (p *Person) Active(now time.Time) bool {
	return !p.Off && (p.Ends == nil || now.Before(*p.Ends))
}

// IDFor suggests a sign-in name for a login or a name.
func IDFor(login string) string {
	if a, err := mail.ParseAddress(login); err == nil {
		login = a.Address
	}
	login, _, _ = strings.Cut(strings.ToLower(login), "@")
	id := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, login)
	id = strings.TrimLeft(id, "-0123456789")
	return id[:min(len(id), 32)]
}
