package gateway

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"cirrusux/internal/aur"
	"cirrusux/internal/build"
	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// Submitting AUR packages (docs/BUILDS.md "AUR packages"). A build keeps
// each package's files with its release. When a person opens one, the
// gateway checks it and compares it with what the AUR has; when they
// confirm, it checks again and pushes one commit with its own key
// (aur_key.go). Nothing here happens by itself, and nothing is asked of
// the AUR until someone opens a package.

const (
	// aurLook is how long a check or a submission may take: it downloads
	// every source the package names.
	aurLook = 10 * time.Minute
	// maxAurSource is the largest source it downloads.
	maxAurSource = 2 << 30
)

// keepAur keeps the AUR packages of a build's pack with its release.
func (s *Server) keepAur(run BuildRun, id, pack string) error {
	if len(run.Pipeline.Aur) == 0 {
		return nil
	}
	pkgs := map[string]map[string][]byte{}
	for _, f := range run.Pipeline.Aur {
		pkgs[path.Base(f)] = map[string][]byte{}
	}
	if err := packFiles(pack, func(h *tar.Header, r io.Reader) error {
		pkg, file, ok := run.Pipeline.AurFile(h.Name)
		if !ok || len(pkgs[pkg]) > aur.MaxFiles {
			return nil // one too many is enough to have it refused
		}
		b, err := io.ReadAll(io.LimitReader(r, aur.MaxFile+1))
		pkgs[pkg][file] = b
		return err
	}); err != nil {
		return err
	}
	var bad []error
	for _, f := range run.Pipeline.Aur {
		pkg := path.Base(f)
		if _, err := s.git.AddAurPackage(run.Repo, id, pkg, pkgs[pkg]); err != nil {
			bad = append(bad, err)
		}
	}
	return errors.Join(bad...)
}

// aurView is a package as it would be submitted, for a person to look over.
type aurView struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Now is the AUR's version, "" for a package that isn't there yet.
	Now string `json:"now,omitempty"`
	// Base is the AUR's newest commit; a submission names the one that was
	// looked at.
	Base string `json:"base"`
	Same bool   `json:"same"`
	aur.Report
	Files     []githost.FileDiff `json:"files"`
	Truncated bool               `json:"truncated"`
	// By is who the commit will be by, which everyone can see on the AUR.
	By string `json:"by"`
	// Key: this server has a key to submit with.
	Key bool `json:"key"`
}

// lookAur checks a release's package, compares it with the AUR's and, if
// then is given, goes on with it while the AUR's copy is there.
func (s *Server) lookAur(ctx context.Context, repo, id, pkg, who string, then func(*githost.AurWork, aurView) error) (aurView, error) {
	rel, err := s.git.Release(repo, id)
	if err != nil {
		return aurView{}, err
	}
	files, err := s.git.AurFiles(repo, id, pkg)
	if err != nil {
		return aurView{}, err
	}
	me := s.author(who)
	v := aurView{Name: pkg, By: me.Name + " <" + me.Email + ">", Key: s.aurKey.there()}
	err = s.git.Aur(ctx, pkg, files, func(w *githost.AurWork) error {
		now, err := w.Info(ctx)
		if err != nil {
			return err
		}
		if now != nil {
			v.Now = now.Version()
		}
		v.Base, v.Same = w.Base, w.Same
		if v.Files, v.Truncated, err = w.Diff(ctx); err != nil {
			return err
		}
		p := aur.Package{Name: pkg, Tag: rel.Tag, Files: files, Now: now}
		if w.Same {
			p.Now = nil // the AUR has it: no complaint about its version
		}
		info, report := aur.Check(ctx, p, s.aurSource)
		v.Version, v.Report = info.Version(), report
		v.Problems = append(s.aurRelease(ctx, repo, rel), v.Problems...)
		if me.Email == "" {
			v.Problems = append(v.Problems, "Your Git profile has no e-mail address, which the AUR's commit needs")
		}
		if then != nil {
			return then(w, v)
		}
		return nil
	})
	return v, err
}

// aurRelease says what keeps a release from having its packages submitted.
func (s *Server) aurRelease(ctx context.Context, repo string, rel githost.Release) []string {
	if rel.Draft {
		return []string{"The release is a draft. Publish it first"}
	}
	out := []string{}
	if rel.Prerelease {
		out = append(out, "The release is a pre-release")
	}
	if sha, err := s.git.Commit(ctx, repo, tagsPrefix+rel.Tag); err != nil || sha != rel.Commit {
		out = append(out, "The tag "+rel.Tag+" was deleted or moved since the release")
	}
	return out
}

// aurSource downloads one of a package's sources and sums it, as anyone
// who builds the package would get it. Like an import, it connects to
// nothing inside this network.
func (s *Server) aurSource(ctx context.Context, url string) (aur.Sums, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, errors.New("the address can't be read")
	}
	req.Header.Set("User-Agent", "CirrusUX")
	res, err := s.aurClient.Do(req)
	switch {
	case errors.Is(err, errPreviewInside):
		return nil, errors.New("it is inside your own network")
	case err != nil:
		return nil, errors.New("its server couldn't be reached")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("its server answered %d", res.StatusCode)
	}
	body := &io.LimitedReader{R: res.Body, N: maxAurSource + 1}
	sums, err := aur.SumsOf(body)
	switch {
	case err != nil:
		return nil, errors.New("it didn't arrive whole")
	case body.N <= 0:
		return nil, fmt.Errorf("it is over %d GB", maxAurSource>>30)
	}
	return sums, nil
}

func newAurClient(allowPrivate bool) *http.Client {
	c := newPreviewClient(allowPrivate)
	c.Timeout = aurLook
	return c
}

// submitAur submits a release's package, if it is still what was looked
// at: base is the AUR's commit it was compared with.
func (s *Server) submitAur(ctx context.Context, repo, id, tag, pkg, base, who string) (string, error) {
	key, ok := s.aurKey.open()
	if !ok {
		return "", githost.Errf(githost.CodeAurNoKey, "This server has no key for the AUR it can use. Create one on the Repositories page")
	}
	commit := ""
	_, err := s.lookAur(ctx, repo, id, pkg, who, func(w *githost.AurWork, v aurView) error {
		switch {
		case v.Same:
			return githost.Errf(githost.CodeAurNotReady, "The AUR has these files of %s already", pkg)
		case v.Base != base:
			return githost.Errf(githost.CodeAurMoved, "%s changed on the AUR since you compared it. Compare it again", pkg)
		case len(v.Problems) > 0:
			return githost.Errf(githost.CodeAurNotReady, "%s isn't ready to submit. %s", pkg, strings.Join(v.Problems, ". "))
		}
		msg := "Update to " + v.Version
		if v.Base == "" {
			msg = "Add " + pkg + " " + v.Version
		}
		var err error
		commit, err = w.Push(ctx, s.author(who), msg, key)
		return err
	})
	if err != nil {
		return "", err
	}
	// It is on the AUR now, whatever happens to the note of it here.
	if err := s.git.AurSubmitted(repo, id, pkg, who, commit); err != nil {
		return "Submitted " + pkg + ", but the release couldn't note it: " + err.Error(), nil
	}
	return "Submitted " + pkg + " as " + commit[:12] + ": https://aur.archlinux.org/packages/" + pkg, nil
}

func (s *Server) aurRoutes(api routes, on func(http.HandlerFunc) http.HandlerFunc) {
	api.HandleFunc("GET /api/git/repos/{name}/releases/{id}/aur/{package}", on(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), aurLook)
		defer cancel()
		v, err := s.lookAur(ctx, r.PathValue("name"), r.PathValue("id"), r.PathValue("package"), userOf(r), nil)
		gitReply(w, v, err)
	}))
	s.aurKeyRoutes(api, on)
}

func init() {
	actionSpecs["git_aur_submit"] = actionSpec{
		label: func(a gitArgs) string {
			return "Submitted " + a["package"] + " to the AUR, from the release " + a["tag"] + " of " + a["name"]
		},
		check: func(a gitArgs, snap *snapshot.Snapshot) error {
			if err := checkReleaseArgs(false)(a, snap); err != nil {
				return err
			}
			if !aur.ValidName(a["package"]) {
				return githost.Errf(githost.CodeNoAur, "Pick a package")
			}
			return nil
		},
		localTimeout: aurLook + time.Minute,
		local: func(s *Server, ctx context.Context, a gitArgs) (*ActionReq, []string, error) {
			if rel, err := s.git.Release(a["name"], a["id"]); err != nil {
				return nil, nil, err
			} else if rel.Tag != a["tag"] {
				return nil, nil, githost.Errf(githost.CodeNoRelease, "That release isn't of the tag %s", a["tag"])
			}
			said, err := s.submitAur(ctx, a["name"], a["id"], a["tag"], a["package"], a["base"], whoAsked(ctx))
			if err != nil {
				return nil, nil, err
			}
			return nil, []string{said}, nil
		},
	}
}

// isAur reports whether a kept file belongs to an AUR package, so it isn't
// one of the release's downloads.
func isAur(p *build.Pipeline, name string) bool {
	_, _, ok := p.AurFile(name)
	return ok
}
