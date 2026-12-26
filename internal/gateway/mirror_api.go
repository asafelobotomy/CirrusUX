package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/people"
	"cirrusux/internal/snapshot"
)

// MirrorView is what the panel may know of the copies to GitHub: never
// the token.
type MirrorView struct {
	TokenSet *time.Time `json:"tokenSet"`
	Default  MirrorRule `json:"default"`
	// The repository's own, when one is asked about.
	Repo     *MirrorRepo `json:"repo,omitempty"`
	LastCopy *time.Time  `json:"lastCopy,omitempty"`
	Error    string      `json:"error,omitempty"`
	// OwnSet is when the repository's own token was set, and User the
	// name it signs in with. CanCopy says a token is there to copy with.
	OwnSet    *time.Time `json:"ownSet,omitempty"`
	User      string     `json:"user,omitempty"`
	CanCopy   bool       `json:"canCopy,omitempty"`
	LastPull  *time.Time `json:"lastPull,omitempty"`
	PullError string     `json:"pullError,omitempty"`
}

func (st *mirrorStore) view(repo string) MirrorView {
	st.mu.Lock()
	defer st.mu.Unlock()
	v := MirrorView{TokenSet: st.f.TokenSet, Default: st.f.Default}
	if repo != "" {
		r := st.f.Repos[repo]
		v.Repo = &r
		if s := st.f.State[repo]; s != nil {
			v.LastCopy, v.Error = s.LastCopy, s.Error
			v.LastPull, v.PullError = s.LastPull, s.PullError
		}
		if o, ok := st.f.Own[repo]; ok {
			v.OwnSet, v.User = &o.Set, o.User
		}
		_, token := st.sign(repo, r.URL)
		v.CanCopy = r.URL != "" && token != ""
	}
	return v
}

func (s *Server) mirrorRoutes(api routes) {
	on := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.git == nil || s.mirror == nil {
				gitError(w, errGitOff())
				return
			}
			h(w, r)
		}
	}
	api.HandleFunc("GET /api/git/mirror", on(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, s.mirror.view("")) }))
	api.HandleFunc("GET /api/git/github/repos", on(s.gitHubList))
	api.HandleFunc("PUT /api/git/mirror/token", on(s.mirrorTokenPut))
	api.HandleFunc("DELETE /api/git/mirror/token", on(s.mirrorTokenDelete))
	api.HandleFunc("GET /api/git/repos/{name}/mirror", on(func(w http.ResponseWriter, r *http.Request) {
		if err := githost.ValidName(r.PathValue("name")); err != nil {
			gitError(w, err)
			return
		}
		writeJSON(w, s.mirror.view(r.PathValue("name")))
	}))
	api.HandleFunc("PUT /api/git/repos/{name}/mirror/token", on(s.mirrorOwnTokenPut))
	api.HandleFunc("DELETE /api/git/repos/{name}/mirror/token", on(s.mirrorOwnTokenDelete))
	api.HandleFunc("POST /api/git/repos/{name}/mirror/copy", on(s.mirrorCopyNow))
	api.HandleFunc("POST /api/git/repos/{name}/mirror/pull", on(s.mirrorPullNow))
}

// mirrorTokenPut sets the GitHub token. Like a build secret, it comes in
// the request body and not through the action queue, which would keep and
// show it; it is never sent back.
func (s *Server) mirrorTokenPut(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Value string `json:"value"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
		gitError(w, errBadBody())
		return
	}
	v := strings.TrimSpace(body.Value)
	if len(v) < 20 || len(v) > 512 || strings.ContainsFunc(v, func(c rune) bool { return c <= ' ' || c > '~' }) {
		gitError(w, githost.Errf(githost.CodeCopyTokenFormat, "That doesn't look like a GitHub token"))
		return
	}
	s.mirror.mu.Lock()
	now := time.Now()
	replaced := s.mirror.f.Token != ""
	s.mirror.f.Token, s.mirror.f.TokenSet = v, &now
	err := s.mirror.save()
	s.mirror.mu.Unlock()
	if err != nil {
		gitError(w, errSave("the GitHub token", err))
		return
	}
	what := "Set the GitHub token for copies"
	if replaced {
		what = "Replaced the GitHub token for copies"
	}
	s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: what + via(r.Context())})
	writeJSON(w, s.mirror.view(""))
}

func (s *Server) mirrorTokenDelete(w http.ResponseWriter, r *http.Request) {
	s.mirror.mu.Lock()
	had := s.mirror.f.Token != ""
	s.mirror.f.Token, s.mirror.f.TokenSet = "", nil
	err := s.mirror.save()
	s.mirror.mu.Unlock()
	if err != nil {
		gitError(w, errSave("the change", err))
		return
	}
	if had {
		s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Deleted the GitHub token for copies" + via(r.Context())})
	}
	writeJSON(w, s.mirror.view(""))
}

// mirrorCopyNow copies a repository at a person's word, whatever its rule
// and its builds say. Still never with force.
func (s *Server) mirrorCopyNow(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.git.Exists(name) {
		gitError(w, errNoRepo(name))
		return
	}
	s.record(AuditEntry{Who: userOf(r), Area: people.Code, What: "Asked for a copy of " + name + " now" + via(r.Context())})
	done, err := s.mirrorRepo(context.WithoutCancel(r.Context()), name, time.Now(), true)
	if err != nil {
		gitError(w, err)
		return
	}
	writeJSON(w, map[string]string{"done": done})
}

// ---- actions: confirmed, logged, and undone by setting the old rule ----

func mirrorHours(a gitArgs) int {
	n, _ := strconv.Atoi(a["hours"])
	return n
}

// mirrorPullHours reads how often to bring in: nothing or 0 is never by
// the clock, and -1 stands for a number that can't be used.
func mirrorPullHours(a gitArgs) int {
	if a["pull"] == "" {
		return 0
	}
	n, err := strconv.Atoi(a["pull"])
	if err != nil || n < 0 || n > mirrorMaxHours {
		return -1
	}
	return n
}

func checkMirror(a gitArgs, snap *snapshot.Snapshot) error {
	if err := checkGitName(a, snap); err != nil {
		return err
	}
	if a["url"] == "" {
		if a["mode"] != "" && a["mode"] != MirrorOff || mirrorPullHours(a) != 0 {
			return githost.Errf(githost.CodeCopyAddress, "Give the repository's address first")
		}
		return nil
	}
	if err := githost.CheckRemoteURL(a["url"]); err != nil {
		return err
	}
	if mirrorPullHours(a) < 0 {
		return githost.Errf(githost.CodeCopyRule, "pull: a whole number of hours from 0 to %d", mirrorMaxHours)
	}
	return checkMirrorRule(a["mode"], mirrorHours(a), true)
}

func checkMirrorDefault(a gitArgs, _ *snapshot.Snapshot) error {
	return checkMirrorRule(a["mode"], mirrorHours(a), false)
}

func ruleArgs(r MirrorRule) (mode, hours string) {
	if r.Mode == MirrorTimer {
		return r.Mode, strconv.Itoa(r.Hours)
	}
	return r.Mode, ""
}

func ruleOf(a gitArgs) MirrorRule {
	r := MirrorRule{Mode: a["mode"]}
	if r.Mode == MirrorTimer {
		r.Hours = mirrorHours(a)
	}
	return r
}

func mirrorAction(s *Server, _ context.Context, a gitArgs) (*ActionReq, []string, error) {
	if !s.git.Exists(a["name"]) {
		return nil, nil, errNoRepo(a["name"])
	}
	st := s.mirror
	st.mu.Lock()
	defer st.mu.Unlock()
	old := st.f.Repos[a["name"]]
	if a["url"] == "" {
		delete(st.f.Repos, a["name"])
		delete(st.f.State, a["name"])
		delete(st.f.Own, a["name"])
	} else {
		if st.f.Repos == nil {
			st.f.Repos = map[string]MirrorRepo{}
		}
		st.f.Repos[a["name"]] = MirrorRepo{URL: a["url"], MirrorRule: ruleOf(a), Pull: mirrorPullHours(a)}
		if old.URL != a["url"] {
			delete(st.f.State, a["name"]) // another place: nothing is there yet
		}
		if old.URL != "" && !githost.SameHost(old.URL, a["url"]) {
			delete(st.f.Own, a["name"]) // its token was for the other host
		}
	}
	mode, hours := ruleArgs(old.MirrorRule)
	pull := ""
	if old.Pull > 0 {
		pull = strconv.Itoa(old.Pull)
	}
	return gitUndo("git_mirror", gitArgs{"name": a["name"], "url": old.URL, "mode": mode, "hours": hours, "pull": pull}), nil, st.save()
}

func mirrorDefaultAction(s *Server, _ context.Context, a gitArgs) (*ActionReq, []string, error) {
	st := s.mirror
	st.mu.Lock()
	defer st.mu.Unlock()
	mode, hours := ruleArgs(st.f.Default)
	st.f.Default = ruleOf(a)
	return gitUndo("git_mirror_default", gitArgs{"mode": mode, "hours": hours}), nil, st.save()
}

func ruleWords(mode string, hours int) string {
	switch mode {
	case MirrorTimer:
		if hours == 1 {
			return "every hour, what has passed its builds"
		}
		return fmt.Sprintf("every %d hours, what has passed its builds", hours)
	case MirrorGreen:
		return "when it changes and its builds pass"
	case MirrorAlways:
		return "whenever it changes, whatever its builds say"
	case "":
		return "the way the server's own setting says"
	}
	return "never by itself"
}

func mirrorLabel(a gitArgs) string {
	if a["url"] == "" {
		return "Stopped copying " + a["name"] + " elsewhere"
	}
	label := "Copy " + a["name"] + " to " + a["url"] + " " + ruleWords(a["mode"], mirrorHours(a))
	switch n := mirrorPullHours(a); {
	case n == 1:
		label += ", and bring in from there every hour"
	case n > 1:
		label += fmt.Sprintf(", and bring in from there every %d hours", n)
	}
	return label
}

func mirrorDefaultLabel(a gitArgs) string {
	return "Copy repositories to GitHub " + ruleWords(a["mode"], mirrorHours(a)) + ", unless a repository says otherwise"
}

func init() {
	actionSpecs["git_mirror"] = actionSpec{label: mirrorLabel, check: checkMirror, local: mirrorAction}
	actionSpecs["git_mirror_default"] = actionSpec{label: mirrorDefaultLabel, check: checkMirrorDefault, local: mirrorDefaultAction}
}
