package gateway

import (
	"log/slog"
	"strings"

	"cirrusux/internal/fsutil"
)

// What the gateway keeps about a repository, it keeps under the
// repository's name: build settings and secrets, waiting release tags,
// copy settings, webhooks, the dependency check's result, access tokens
// and builds. All of it follows the repository when its name changes,
// waits with it in Deleted repositories under a name no repository can
// have, and comes back with it. A new repository that takes a name starts
// with none of it: a secret or a webhook is never handed to another
// repository because it is called the same.

// repoMoved is called after a repository changed its name, went to
// Deleted repositories (to is trashBuilds of its id) or came back. What an
// earlier repository left under the new name goes first.
func (s *Server) repoMoved(from, to string) {
	s.repoForget(to)
	if s.buildSettings != nil {
		s.buildSettings.rename(from, to)
	}
	if s.tagWaits != nil {
		s.tagWaits.rename(from, to)
	}
	if s.secrets != nil {
		s.secrets.rename(from, to)
	}
	if s.mirror != nil {
		s.mirror.rename(from, to)
	}
	if s.webhooks != nil {
		s.webhooks.rename(from, to)
	}
	s.deps.move(from, to)
	s.gitTokens.renameRepo(from, to)
	s.buildsMoved(from, to)
}

// repoForget deletes all that is kept under a name: after a repository was
// made, so it starts clean, and after a deleted one went for good.
func (s *Server) repoForget(name string) {
	if s.buildSettings != nil {
		s.buildSettings.drop(name)
	}
	if s.tagWaits != nil {
		s.tagWaits.set(name, nil)
	}
	if s.secrets != nil {
		s.secrets.drop(name)
	}
	if s.mirror != nil {
		s.mirror.drop(name)
	}
	if s.webhooks != nil {
		s.webhooks.drop(name)
	}
	s.deps.move(name, "")
	s.gitTokens.dropRepo(name)
	if s.builds != nil {
		s.builds.drop(name)
	}
}

// repoSweep forgets what waits for deleted repositories that have gone for
// good since, by Empty or by their age.
func (s *Server) repoSweep() {
	left, err := s.git.ListTrash()
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, t := range left {
		keep[trashBuilds(t.ID)] = true
	}
	for _, name := range s.waitingNames() {
		if !keep[name] {
			s.repoForget(name)
		}
	}
}

// waitingNames are the names of deleted repositories anything is kept under.
func (s *Server) waitingNames() []string {
	seen := map[string]bool{}
	add := func(name string) {
		if strings.HasPrefix(name, trashBuilds("")) {
			seen[name] = true
		}
	}
	if st := s.buildSettings; st != nil {
		st.mu.Lock()
		for k := range st.m {
			add(k)
		}
		st.mu.Unlock()
	}
	if st := s.tagWaits; st != nil {
		for _, k := range st.repos() {
			add(k)
		}
	}
	if st := s.secrets; st != nil {
		st.mu.Lock()
		for k := range st.m {
			add(k)
		}
		st.mu.Unlock()
	}
	if st := s.mirror; st != nil {
		st.mu.Lock()
		for k := range st.f.Repos {
			add(k)
		}
		st.mu.Unlock()
	}
	if st := s.webhooks; st != nil {
		st.mu.Lock()
		for k := range st.f.Repos {
			add(k)
		}
		st.mu.Unlock()
	}
	if st := s.deps; st != nil {
		st.mu.Lock()
		for k := range st.m {
			add(k)
		}
		st.mu.Unlock()
	}
	if t := s.gitTokens; t != nil {
		t.mu.Lock()
		for _, tok := range t.list {
			add(tok.Repo)
		}
		t.mu.Unlock()
	}
	if b := s.builds; b != nil {
		b.mu.Lock()
		for _, r := range b.runs {
			add(r.Repo)
		}
		b.mu.Unlock()
	}
	names := make([]string, 0, len(seen))
	for k := range seen {
		names = append(names, k)
	}
	return names
}

// drop forgets a repository's build settings.
func (st *buildSettingsStore) drop(repo string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.m[repo]; ok {
		delete(st.m, repo)
		if err := fsutil.WriteJSON(st.path, st.m, 0o600); err != nil {
			slog.Warn("build settings", "err", err)
		}
	}
}

// drop forgets a repository's copy settings, with its own token.
func (st *mirrorStore) drop(repo string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	_, a := st.f.Repos[repo]
	_, b := st.f.State[repo]
	_, c := st.f.Own[repo]
	if !a && !b && !c {
		return
	}
	delete(st.f.Repos, repo)
	delete(st.f.State, repo)
	delete(st.f.Own, repo)
	if err := st.save(); err != nil {
		slog.Warn("copy settings", "err", err)
	}
}
