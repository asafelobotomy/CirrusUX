package gateway

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/githost"
	"cirrusux/internal/people"
)

// Who's who on commits: the name and the e-mail addresses each person says
// are theirs, which is all their Git profile is counted by. Nobody proves
// an address: it decides whose square lights up, and gives no access.

// GitPerson is what one signed-in person says about themselves.
type GitPerson struct {
	Name   string   `json:"name"`
	Emails []string `json:"emails"`
}

type gitPeople struct {
	path string
	mu   sync.Mutex
	m    map[string]GitPerson
}

const maxGitEmails = 20

func openGitPeople(path string) *gitPeople {
	st := &gitPeople{path: path, m: map[string]GitPerson{}}
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &st.m); err != nil {
			slog.Warn("git profiles: starting empty", "err", err)
			st.m = map[string]GitPerson{}
		}
	}
	return st
}

// get is what a person said, or a first guess: someone who signs in with
// an e-mail address probably commits with it.
func (st *gitPeople) get(user string) GitPerson {
	st.mu.Lock()
	defer st.mu.Unlock()
	p, ok := st.m[user]
	if !ok {
		p.Emails = []string{}
		if e, err := cleanEmail(user); err == nil {
			p.Emails = []string{e}
		}
	}
	p.Emails = slices.Clone(p.Emails)
	return p
}

func (st *gitPeople) set(user string, p GitPerson) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	old, had := st.m[user]
	st.m[user] = p
	if err := fsutil.WriteJSON(st.path, st.m, 0o600); err != nil {
		if had {
			st.m[user] = old
		} else {
			delete(st.m, user)
		}
		return errSave("your Git profile", err)
	}
	return nil
}

func cleanEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", githost.Errf(githost.CodeSetting, "%q isn't an e-mail address", s)
	}
	return s, nil
}

func (p GitPerson) clean() (GitPerson, error) {
	out := GitPerson{Name: strings.TrimSpace(p.Name), Emails: []string{}}
	if utf8.RuneCountInString(out.Name) > 80 || strings.ContainsAny(out.Name, "\r\n") {
		return out, githost.Errf(githost.CodeSetting, "a name is one line of up to 80 characters")
	}
	if len(p.Emails) > maxGitEmails {
		return out, githost.Errf(githost.CodeSetting, "up to %d e-mail addresses", maxGitEmails)
	}
	for _, e := range p.Emails {
		c, err := cleanEmail(e)
		if err != nil {
			return out, err
		}
		if !slices.Contains(out.Emails, c) {
			out.Emails = append(out.Emails, c)
		}
	}
	return out, nil
}

func (s *Server) gitMePut(w http.ResponseWriter, r *http.Request) {
	var body GitPerson
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		gitError(w, errBadBody())
		return
	}
	p, err := body.clean()
	if err == nil {
		err = s.gitPeople.set(userOf(r), p)
	}
	if err != nil {
		gitError(w, err)
		return
	}
	s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Changed the name and e-mail addresses on their Git profile" + via(r.Context())})
	writeJSON(w, p)
}

// EmailSeen is an address found on commits.
type EmailSeen struct {
	Email   string    `json:"email"`
	Name    string    `json:"name"`
	Commits int       `json:"commits"`
	Last    time.Time `json:"last"`
	Mine    bool      `json:"mine"`
}

// RepoActivity is how much happened in one repository.
type RepoActivity struct {
	Name string `json:"name"`
	All  int    `json:"all"`
	Mine int    `json:"mine"`
	// Weeks is the commits in each of the last twelve weeks, oldest first.
	Weeks [activityWeeks]int `json:"weeks"`
}

const (
	activityWeeks  = 12
	activityYears  = 5
	activityRecent = 12
	maxEmailsSeen  = 100
)

type repoCommit struct {
	Repo string `json:"repo"`
	githost.RecentCommit
}

// GitActivity is what the Repositories page and a Git profile show.
type GitActivity struct {
	Me GitPerson `json:"me"`
	// Days holds, by date, how many commits everyone made and how many of
	// them are the person's own.
	Days       map[string][2]int `json:"days"`
	Repos      []RepoActivity    `json:"repos"`
	Emails     []EmailSeen       `json:"emails"`
	Recent     []repoCommit      `json:"recent"`
	RecentMine []repoCommit      `json:"recentMine"`
	// First is the person's first commit here.
	First *time.Time `json:"first,omitempty"`
}

func (s *Server) gitActivity(w http.ResponseWriter, r *http.Request) {
	repos, err := s.git.List(r.Context())
	if err != nil {
		gitError(w, err)
		return
	}
	me, now := s.gitPeople.get(userOf(r)), time.Now().In(s.zone)
	a := GitActivity{Me: me, Days: map[string][2]int{}, Repos: []RepoActivity{}, Emails: []EmailSeen{},
		Recent: []repoCommit{}, RecentMine: []repoCommit{}}
	mine := map[string]bool{}
	for _, e := range me.Emails {
		mine[e] = true
	}
	seen := map[string]*EmailSeen{}
	since := now.AddDate(-activityYears, 0, 0)
	for _, repo := range repos {
		h, err := s.git.History(r.Context(), repo.Name)
		if err != nil {
			slog.Warn("git activity", "repo", repo.Name, "err", err)
		}
		a.Repos = append(a.Repos, a.count(repo.Name, h, mine, seen, since, now))
		for _, c := range h.Recent {
			rc := repoCommit{repo.Name, c}
			a.Recent = append(a.Recent, rc)
			if mine[strings.ToLower(c.Email)] {
				a.RecentMine = append(a.RecentMine, rc)
			}
		}
	}
	for _, e := range seen {
		a.Emails = append(a.Emails, *e)
	}
	slices.SortFunc(a.Emails, func(x, y EmailSeen) int { return y.Commits - x.Commits })
	a.Emails = a.Emails[:min(len(a.Emails), maxEmailsSeen)]
	a.Recent, a.RecentMine = newest(a.Recent), newest(a.RecentMine)
	writeJSON(w, a)
}

// count adds a repository's commits to the days and addresses.
func (a *GitActivity) count(name string, h githost.History, mine map[string]bool, seen map[string]*EmailSeen, since, now time.Time) RepoActivity {
	ra := RepoActivity{Name: name, All: len(h.Commits)}
	for _, c := range h.Commits {
		e := seen[c.Email]
		if e == nil {
			e = &EmailSeen{Email: c.Email, Name: c.Name, Mine: mine[c.Email], Last: c.At}
			seen[c.Email] = e
		}
		e.Commits++
		if c.At.After(e.Last) {
			e.Last, e.Name = c.At, c.Name
		}
		if e.Mine {
			ra.Mine++
			if a.First == nil || c.At.Before(*a.First) {
				at := c.At
				a.First = &at
			}
		}
		if c.At.Before(since) || c.At.After(now.Add(24*time.Hour)) {
			continue // too old to show, or from a clock set wrong
		}
		day := c.At.In(now.Location()).Format(time.DateOnly)
		n := a.Days[day]
		n[0]++
		if e.Mine {
			n[1]++
		}
		a.Days[day] = n
		if wk := int(now.Sub(c.At) / (7 * 24 * time.Hour)); c.At.Before(now) && wk < activityWeeks {
			ra.Weeks[activityWeeks-1-wk]++
		}
	}
	return ra
}

func newest(list []repoCommit) []repoCommit {
	slices.SortFunc(list, func(x, y repoCommit) int { return y.Time.Compare(x.Time) })
	return list[:min(len(list), activityRecent)]
}
