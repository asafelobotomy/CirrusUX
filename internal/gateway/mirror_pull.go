package gateway

import (
	"context"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
)

// Bringing in what a repository's copy elsewhere has and this server
// lacks (docs/GIT.md): when a person presses the button, or every so many
// hours or minutes when the repository says so. Nothing made here is
// overwritten or deleted.

const (
	pullWho = "Timed bring-in"
	// pullRetry is the least time between two tries while bringing in fails.
	pullRetry = 15 * time.Minute
)

// every is the time between bring-ins by the clock; 0 is never.
func (r MirrorRepo) every() time.Duration {
	if r.PullMinutes > 0 {
		return time.Duration(r.PullMinutes) * time.Minute
	}
	return time.Duration(r.Pull) * time.Hour
}

func (s *Server) mirrorPullNow(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.git.Exists(name) {
		gitError(w, errNoRepo(name))
		return
	}
	who, note := userOf(r), via(r.Context())
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	done, _, place, err := s.mirrorPull(ctx, name, who)
	if err != nil {
		if place == "" {
			gitError(w, err)
			return
		}
		_, msg := gitStatus(err)
		s.record(AuditEntry{Who: who, What: "Bringing in " + name + " from " + place + " (failed)" + note, Result: msg})
		http.Error(w, msg, http.StatusBadGateway)
		return
	}
	s.record(AuditEntry{Who: who, What: done + note})
	writeJSON(w, map[string]string{"done": done})
}

// mirrorPull brings a repository in from its address once. It returns
// what it did in words, whether anything moved, and the place's name
// (empty when it never got as far as asking there).
func (s *Server) mirrorPull(ctx context.Context, name, who string) (done string, moved bool, place string, err error) {
	st := s.mirror
	st.mu.Lock()
	url := st.f.Repos[name].URL
	user, token := st.sign(name, url)
	var had map[string]string
	if p := st.f.State[name]; p != nil {
		had = p.There // replaced whole, never changed
	}
	st.mu.Unlock()
	if url == "" {
		return "", false, "", githost.Errf(githost.CodeCopyAddress, "%s has no address to bring in from", name)
	}
	place = githost.Place(url)
	before := s.pushRefs(ctx, name)
	got, err := s.git.PullIn(ctx, name, url, user, token, had)
	if err != nil {
		return "", false, place, err
	}
	s.mirrorSave(name, func(m *mirrorState) { m.There = got.There })
	done = place + " has nothing for " + name + " that this server lacks"
	if len(got.Moved) > 0 {
		done = "Brought in " + refCount(got.Moved) + " of " + name + " from " + place + ": " + shortRefs(got.Moved)
	}
	if len(got.Held) > 0 {
		done += ". Left alone, because they differ here: " + shortRefs(got.Held)
	}
	if len(got.Moved) > 0 {
		if err := s.git.FixHead(ctx, name); err == nil {
			// The copy that failed for want of these commits can go again.
			s.mirrorSave(name, func(m *mirrorState) { m.Error, m.Tried = "", "" })
		}
		go s.syncPullsAfter(name, who)
		go s.afterPush(name, who, before, false)
	}
	return done, len(got.Moved) > 0, place, nil
}

// pullDue brings a repository in when it asks for that by the clock and
// its hours have passed. Activity hears of it when something came in, and
// once when it starts or stops failing.
func (s *Server) pullDue(ctx context.Context, name string, now time.Time) {
	st := s.mirror
	st.mu.Lock()
	cfg := st.f.Repos[name]
	var last *time.Time
	was := ""
	var had map[string]string
	if p := st.f.State[name]; p != nil {
		last, was, had = p.LastPull, p.PullError, p.There
	}
	user, token := st.sign(name, cfg.URL)
	st.mu.Unlock()
	every := cfg.every()
	if was != "" {
		every = max(every, pullRetry)
	}
	// The clock ticks each minute, give or take: a few seconds early is due.
	if cfg.URL == "" || cfg.every() == 0 || last != nil && now.Sub(*last) < every-5*time.Second || !s.git.Exists(name) {
		return
	}
	// Asking what is there is quick and holds up no push; when it is what it
	// was, there is nothing to fetch.
	if was == "" && had != nil {
		if refs, err := s.git.RemoteRefs(ctx, name, cfg.URL, user, token); err == nil && maps.Equal(refs, had) {
			s.mirrorSave(name, func(m *mirrorState) { m.LastPull = &now })
			return
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	done, moved, place, err := s.mirrorPull(ctx, name, pullWho)
	msg := ""
	if err != nil {
		_, msg = gitStatus(err)
		slog.Info("timed bring-in failed", "repo", name, "from", place, "msg", msg)
	}
	s.mirrorSave(name, func(m *mirrorState) { m.LastPull, m.PullError = &now, msg })
	switch {
	case err != nil && msg != was:
		s.record(AuditEntry{Who: pullWho, What: "Bringing in " + name + " from " + place + " (failed)", Result: msg})
		s.notice(NoticePull, name, "Bringing in "+name+" from "+place+" stopped", msg, repoLink(name, "settings"))
	case err == nil && (moved || was != ""):
		s.record(AuditEntry{Who: pullWho, What: done})
	}
}

// shortRefs names up to maxPushNamed branches and tags.
func shortRefs(refs []string) string {
	var parts []string
	for i, ref := range refs {
		if i == maxPushNamed {
			parts = append(parts, "and more")
			break
		}
		if tag, ok := strings.CutPrefix(ref, tagsPrefix); ok {
			parts = append(parts, "tag "+tag)
		} else {
			parts = append(parts, strings.TrimPrefix(ref, headsPrefix))
		}
	}
	return strings.Join(parts, ", ")
}
