package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/people"
)

// The People page: who has an account, what each may do, and the sign-in
// rules. Owners only, but for a person's own sign-in (people_me.go).

func (s *Server) peopleRoutes(api routes) {
	api.HandleFunc("GET /api/people", s.peopleList)
	api.HandleFunc("POST /api/people", s.personAdd)
	api.HandleFunc("PUT /api/people/{id}", s.personPut)
	api.HandleFunc("DELETE /api/people/{id}", s.personDelete)
	api.HandleFunc("POST /api/people/{id}/invite", s.personInvite)
	api.HandleFunc("POST /api/people/{id}/reset", s.personReset)
	api.HandleFunc("PUT /api/people/rules", s.rulesPut)
	api.HandleFunc("PUT /api/people/roles", s.rolesPut)
	api.HandleFunc("PUT /api/people/shared", s.sharedPut)
	api.HandleFunc("DELETE /api/people/requests/{login}", s.requestDelete)
	api.HandleFunc("GET /api/me/signin", s.mySignin)
	api.HandleFunc("PUT /api/me/password", s.myPassword)
	api.HandleFunc("POST /api/me/totp", s.myTOTPStart)
	api.HandleFunc("PUT /api/me/totp", s.myTOTPOn)
	api.HandleFunc("DELETE /api/me/totp", s.myTOTPOff)
	api.HandleFunc("POST /api/me/recovery", s.myRecovery)
	api.HandleFunc("POST /api/me/signout", s.mySignout)
}

// PersonView is an account as the panel shows it: nothing secret.
type PersonView struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Role       string          `json:"role"`
	Perms      people.Perms    `json:"perms"` // only what differs from the role
	Folders    []people.Folder `json:"folders"`
	Tailscale  string          `json:"tailscale"`
	FromConfig bool            `json:"fromConfig"`
	Password   bool            `json:"password"`
	MustChange bool            `json:"mustChange"`
	TwoStep    bool            `json:"twoStep"`
	Invited    *time.Time      `json:"invited"` // until when
	Off        bool            `json:"off"`
	Locked     bool            `json:"locked"`
	Ends       *time.Time      `json:"ends"`
	Created    time.Time       `json:"created"`
	LastSeen   *time.Time      `json:"lastSeen"`
}

func viewPerson(p people.Person) PersonView {
	v := PersonView{ID: p.ID, Name: p.Name, Role: p.Role, Perms: p.Perms, Folders: p.Folders, Tailscale: p.Tailscale, FromConfig: p.FromConfig,
		Password: p.Password != "", MustChange: p.MustChange, TwoStep: p.TOTP != nil, Off: p.Off, Locked: p.Locked, Ends: p.Ends, Created: p.Created, LastSeen: p.LastSeen}
	if p.Invite != nil && time.Now().Before(p.Invite.Expires) {
		v.Invited = &p.Invite.Expires
	}
	if v.Perms == nil {
		v.Perms = people.Perms{}
	}
	if v.Folders == nil {
		v.Folders = []people.Folder{}
	}
	return v
}

// levelsOf is what a person has in each area, for the panel to go by.
func levelsOf(a people.Access) people.Perms {
	out := people.Perms{}
	for _, area := range people.Areas {
		out[area] = a.Level(area)
	}
	return out
}

func (s *Server) peopleList(w http.ResponseWriter, r *http.Request) {
	list := []PersonView{}
	for _, p := range s.people.People() {
		list = append(list, viewPerson(p))
	}
	reqs := s.people.Requests()
	if reqs == nil {
		reqs = []people.Request{}
	}
	shared := "none"
	if s.local != nil && s.local.shared() != "" {
		shared = "on"
	} else if s.people.SharedOff() != "" {
		shared = "off"
	}
	broken := ""
	if err := s.people.Broken(); err != nil {
		broken = err.Error()
	}
	writeJSON(w, map[string]any{
		"people": list, "requests": reqs, "rules": s.people.Rules(), "roles": s.people.StartsWith(), "starts": people.Starts,
		"tailnet": s.tailnetPeople(r.Context()), "local": s.local != nil, "shared": shared, "broken": broken, "auth": s.cfg.Auth,
	})
}

// tailnetPeople are the logins with a device on the gateway's tailnet.
func (s *Server) tailnetPeople(ctx context.Context) []people.Request {
	out := []people.Request{}
	if s.cfg.Auth != "tailscale" || s.tailscaleStatus == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := s.tailscaleStatus(ctx)
	if err != nil {
		return out
	}
	return parseTailnet(b)
}

func tailscaleStatus(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
}

func parseTailnet(b []byte) []people.Request {
	out := []people.Request{}
	var st struct {
		User map[string]struct{ LoginName, DisplayName string }
	}
	if json.Unmarshal(b, &st) != nil {
		return out
	}
	for _, u := range st.User {
		// Tagged devices belong to nobody and have a made-up login.
		if l := strings.ToLower(u.LoginName); l != "" && l != "tagged-devices" {
			out = append(out, people.Request{Login: l, Name: u.DisplayName})
		}
	}
	slices.SortFunc(out, func(a, b people.Request) int { return cmp.Compare(a.Login, b.Login) })
	return out
}

// PersonEdit is what an owner sets about someone. A field left out stays
// as it is.
type PersonEdit struct {
	ID        string           `json:"id"` // only when adding
	Name      *string          `json:"name"`
	Role      *string          `json:"role"`
	Perms     *people.Perms    `json:"perms"`
	Folders   *[]people.Folder `json:"folders"`
	Tailscale *string          `json:"tailscale"`
	Off       *bool            `json:"off"`
	Ends      *string          `json:"ends"` // a date, or ""
	// Password is a first one to pass on: the person must change it.
	Password string `json:"password"`
}

func (e PersonEdit) apply(p *people.Person, zone *time.Location) error {
	set := func(to *string, from *string) {
		if from != nil {
			*to = strings.TrimSpace(*from)
		}
	}
	set(&p.Name, e.Name)
	set(&p.Role, e.Role)
	if e.Tailscale != nil {
		p.Tailscale = strings.ToLower(strings.TrimSpace(*e.Tailscale))
	}
	if e.Perms != nil {
		p.Perms = *e.Perms
	}
	if p.Role == people.Owner {
		p.Perms = nil
	}
	if e.Folders != nil {
		p.Folders = *e.Folders
	}
	if e.Off != nil {
		p.Off = *e.Off
	}
	if e.Ends != nil {
		p.Ends = nil
		if *e.Ends != "" {
			d, err := time.ParseInLocation(time.DateOnly, *e.Ends, zone)
			if err != nil {
				return errors.New("a date looks like 2027-01-31")
			}
			d = d.AddDate(0, 0, 1) // the whole of that day still counts
			p.Ends = &d
		}
	}
	if e.Password != "" {
		h, err := HashLocalPassword(e.Password)
		if err != nil {
			return err
		}
		p.Password, p.MustChange, p.Invite, p.Locked = h, true, nil, false
	}
	return nil
}

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(v); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return false
	}
	return true
}

func peopleError(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	switch {
	case errors.Is(err, people.ErrNoPerson):
		code = http.StatusNotFound
	case errors.Is(err, people.ErrLastOwner):
		code = http.StatusConflict
	}
	http.Error(w, sentence(err.Error()), code)
}

// recordPeople writes a change to accounts to the log.
func (s *Server) recordPeople(who, what string) {
	s.record(AuditEntry{Who: who, Area: areaPeople, What: what})
}

// AddPerson makes an account. who is the owner it is made by.
func (s *Server) AddPerson(who string, e PersonEdit) (PersonView, error) {
	p := people.Person{ID: strings.TrimSpace(e.ID), Role: people.Member}
	if p.ID == s.cfg.Local.User || p.ID == devUser {
		return PersonView{}, errors.New("that name is taken by the panel itself")
	}
	if err := e.apply(&p, s.zone); err != nil {
		return PersonView{}, err
	}
	if err := s.people.Add(p); err != nil {
		return PersonView{}, err
	}
	p, _ = s.people.Get(p.ID)
	s.recordPeople(who, "Made an account for "+p.ID+" ("+p.Role+")")
	return viewPerson(p), nil
}

func (s *Server) personAdd(w http.ResponseWriter, r *http.Request) {
	var e PersonEdit
	if !readBody(w, r, &e) {
		return
	}
	v, err := s.AddPerson(userOf(r), e)
	if err != nil {
		peopleError(w, err)
		return
	}
	writeJSONStatus(w, http.StatusCreated, v)
}

func (s *Server) personPut(w http.ResponseWriter, r *http.Request) {
	var e PersonEdit
	if !readBody(w, r, &e) {
		return
	}
	id := r.PathValue("id")
	var was people.Person
	err := s.people.Update(id, func(p *people.Person) error {
		was = *p
		return e.apply(p, s.zone)
	})
	if err != nil {
		peopleError(w, err)
		return
	}
	p, _ := s.people.Get(id)
	if e.Password != "" && s.local != nil {
		s.local.signOutAll(id, "", "")
	}
	s.endTerminals()
	if what := s.changed(was, p, e.Password != ""); what != "" {
		s.recordPeople(userOf(r), what)
	}
	writeJSON(w, viewPerson(p))
}

// changed puts a change to someone into words.
func (s *Server) changed(was, p people.Person, password bool) string {
	var out []string
	add := func(yes bool, f string, a ...any) {
		if yes {
			out = append(out, fmt.Sprintf(f, a...))
		}
	}
	add(was.Role != p.Role, "role from %s to %s", was.Role, p.Role)
	for _, area := range people.Areas {
		a, b := was.Perms[area], p.Perms[area]
		add(a != b, "%s from %s to %s", area, cmp.Or(a, "what the role gives"), cmp.Or(b, "what the role gives"))
	}
	add(!slices.Equal(was.Folders, p.Folders), "folders")
	add(was.Name != p.Name, "name")
	add(was.Tailscale != p.Tailscale, "Tailscale login")
	add(!was.Off && p.Off, "switched off")
	add(was.Off && !p.Off, "switched on")
	add((was.Ends == nil) != (p.Ends == nil) || was.Ends != nil && !was.Ends.Equal(*p.Ends), "end date")
	add(password, "a temporary password")
	if len(out) == 0 {
		return ""
	}
	return "Changed the account " + p.ID + ": " + strings.Join(out, ", ")
}

func (s *Server) personDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.people.Remove(id); err != nil {
		peopleError(w, err)
		return
	}
	// A later person of the same name starts with nothing of theirs.
	if s.local != nil {
		s.local.signOutAll(id, "", "")
	}
	if s.gitTokens != nil {
		s.gitTokens.dropOwner(id)
	}
	s.endTerminals()
	s.store.DropUI(id)
	s.recordPeople(userOf(r), "Removed the account "+id)
	w.WriteHeader(http.StatusNoContent)
}

const inviteFor = 48 * time.Hour

// Invite makes a link with which a person chooses their own password. The
// link is shown once; only its hash is kept.
func (s *Server) Invite(who, id string) (token string, until time.Time, err error) {
	if s.local == nil || !s.people.Rules().Password {
		return "", until, errors.New("passwords are off here: they need the panel's local address (CIRRUS_LOCAL_LISTEN) and the password sign-in rule")
	}
	token, until = newSecret(), time.Now().Add(inviteFor).UTC()
	err = s.people.Update(id, func(p *people.Person) error {
		p.Invite = &people.Invite{Hash: hashToken(token), Expires: until}
		return nil
	})
	if err == nil {
		s.recordPeople(who, "Made a link for "+id+" to choose a password with")
	}
	return token, until, err
}

func (s *Server) personInvite(w http.ResponseWriter, r *http.Request) {
	token, until, err := s.Invite(userOf(r), r.PathValue("id"))
	if err != nil {
		peopleError(w, err)
		return
	}
	writeJSON(w, map[string]any{"path": "/join/" + token, "base": s.localBase(r), "expires": until})
}

// localBase is the local address as another device would open it.
func (s *Server) localBase(r *http.Request) string {
	if viaLocal(r) {
		return "https://" + r.Host
	}
	port := s.cfg.Local.Listen[strings.LastIndexByte(s.cfg.Local.Listen, ':')+1:]
	_, ips := localNames(s.cfg)
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil && v4.IsPrivate() {
			return "https://" + v4.String() + ":" + port
		}
	}
	return "https://" + cmp.Or(s.cfg.GatewayName, hostname()) + ":" + port
}

// personReset helps someone who can't get in: it unlocks the account, and
// can turn off codes whose app was lost.
func (s *Server) personReset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TwoStep bool `json:"twoStep"`
	}
	if !readBody(w, r, &body) {
		return
	}
	id := r.PathValue("id")
	if err := s.people.Update(id, func(p *people.Person) error {
		p.Locked = false
		if body.TwoStep {
			p.TOTP = nil
		}
		return nil
	}); err != nil {
		peopleError(w, err)
		return
	}
	what := "Unlocked the account " + id
	if body.TwoStep {
		what = "Turned off two-step sign-in for " + id
	}
	if s.local != nil {
		s.local.forgive(id)
		if body.TwoStep {
			s.local.signOutAll(id, "", "")
		}
	}
	s.recordPeople(userOf(r), what)
	p, _ := s.people.Get(id)
	writeJSON(w, viewPerson(p))
}

// SetRules changes the sign-in rules for everyone.
func (s *Server) SetRules(who string, rules people.Rules) error {
	if err := s.people.SetRules(rules); err != nil {
		return err
	}
	s.recordPeople(who, "Changed the sign-in rules")
	return nil
}

func (s *Server) rulesPut(w http.ResponseWriter, r *http.Request) {
	rules := s.people.Rules()
	if !readBody(w, r, &rules) {
		return
	}
	if err := s.SetRules(userOf(r), rules); err != nil {
		peopleError(w, err)
		return
	}
	writeJSON(w, s.people.Rules())
}

func (s *Server) rolesPut(w http.ResponseWriter, r *http.Request) {
	var m map[string]people.Perms
	if !readBody(w, r, &m) {
		return
	}
	if err := s.people.SetStarts(m); err != nil {
		peopleError(w, err)
		return
	}
	s.endTerminals()
	s.recordPeople(userOf(r), "Changed what the roles start with")
	writeJSON(w, s.people.StartsWith())
}

// sharedPut turns the shared local password off, or on again.
func (s *Server) sharedPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On bool `json:"on"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if s.local == nil || !s.local.sharedOn("") {
		http.Error(w, "There is no shared password (sudo cirrusux-setup panel-passwd sets one)", http.StatusConflict)
		return
	}
	tag, what := "", "Turned the shared password for the home network on"
	if !body.On {
		tag, what = s.local.sharedTag(), "Turned the shared password for the home network off"
	}
	if err := s.people.SetSharedOff(tag); err != nil {
		peopleError(w, err)
		return
	}
	s.endTerminals()
	s.recordPeople(userOf(r), what)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requestDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.people.DropRequest(r.PathValue("login")); err != nil {
		peopleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// endTerminals closes the terminals of people who may no longer have one.
func (s *Server) endTerminals() {
	s.terms.mu.Lock()
	var gone []*termSession
	for _, t := range s.terms.sessions {
		if a, ok := s.accessNow(t.owner); !ok || !a.At(people.Terminal, people.Allowed) {
			gone = append(gone, t)
		}
	}
	s.terms.mu.Unlock()
	for _, t := range gone {
		s.stopTerminal(t, "this account may no longer use the terminal")
	}
}
