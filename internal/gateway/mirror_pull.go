package gateway

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
)

// Bringing in what a repository's copy elsewhere has and this server
// lacks (docs/GIT.md): when a person presses the button, or every so many
// hours when the repository says so. Only forwards: nothing here is
// overwritten or deleted.

const pullWho = "Timed bring-in"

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
	st.mu.Unlock()
	if url == "" {
		return "", false, "", githost.Errf(githost.CodeCopyAddress, "%s has no address to bring in from", name)
	}
	place = githost.Place(url)
	before := s.pushRefs(ctx, name)
	got, err := s.git.PullIn(ctx, name, url, user, token)
	if err != nil {
		return "", false, place, err
	}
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
	if p := st.f.State[name]; p != nil {
		last, was = p.LastPull, p.PullError
	}
	st.mu.Unlock()
	if cfg.URL == "" || cfg.Pull < 1 || last != nil && now.Sub(*last) < time.Duration(cfg.Pull)*time.Hour || !s.git.Exists(name) {
		return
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
