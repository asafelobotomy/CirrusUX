package gateway

import (
	"context"
	"net/http"
	"strings"
	"time"

	"cirrusux/internal/githost"
)

// Bringing in from GitHub what a repository's copy there has and this
// server lacks (docs/GIT.md). Only when a person presses the button, and
// only forwards: nothing here is overwritten or deleted.

func (s *Server) mirrorPullNow(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.git.Exists(name) {
		gitError(w, errNoRepo(name))
		return
	}
	s.mirror.mu.Lock()
	url, token := s.mirror.f.Repos[name].URL, s.mirror.f.Token
	s.mirror.mu.Unlock()
	if url == "" {
		gitError(w, githost.Errf(githost.CodeCopyAddress, "%s has no GitHub address set", name))
		return
	}
	who, note := userOf(r), via(r.Context())
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	before := s.pushRefs(ctx, name)
	got, err := s.git.PullIn(ctx, name, url, token)
	if err != nil {
		_, msg := gitStatus(err)
		s.record(AuditEntry{Who: who, What: "Bringing in " + name + " from GitHub (failed)" + note, Result: msg})
		http.Error(w, msg, http.StatusBadGateway)
		return
	}
	done := "GitHub has nothing for " + name + " that this server lacks"
	if len(got.Moved) > 0 {
		done = "Brought in " + refCount(got.Moved) + " of " + name + " from GitHub: " + shortRefs(got.Moved)
	}
	if len(got.Held) > 0 {
		done += ". Left alone, because they differ here: " + shortRefs(got.Held)
	}
	s.record(AuditEntry{Who: who, What: done + note})
	if len(got.Moved) > 0 {
		if err := s.git.FixHead(ctx, name); err == nil {
			// The copy that failed for want of these commits can go again.
			s.mirrorSave(name, func(m *mirrorState) { m.Error, m.Tried = "", "" })
		}
		go s.syncPullsAfter(name, who)
		go s.afterPush(name, who, before, false)
	}
	writeJSON(w, map[string]string{"done": done})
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
