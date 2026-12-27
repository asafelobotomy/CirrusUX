package githost

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// Bringing in what a repository's copy on GitHub has and this server
// lacks: a pull request merged there, say. A branch moves when GitHub's is
// ahead of it, a branch or tag that isn't here is made, and nothing made
// here is overwritten or deleted. A branch rewritten there is followed only
// if it is here exactly as it last was there, so all it held came from
// there, and never the default branch or one of a repository that protects
// them all.

// Pulled is what PullIn did.
type Pulled struct {
	// Moved are the branches and tags (full names) made or moved forward.
	Moved []string
	// Held are the ones GitHub has differently and that were left alone:
	// a branch whose history parted ways, a tag that names something else.
	Held []string
	// There are the branches and tags the other place has.
	There map[string]string
}

// pullRefs is where GitHub's branches and tags land before they are
// compared. It is under refs/cirrus, which clients never see.
const pullRefs = "refs/cirrus/pull/"

// PullIn fetches a repository's copy at url and moves this one forward to
// it. token may be empty for a public repository. had is what the last
// PullIn found there.
func (h *Host) PullIn(ctx context.Context, name, url, user, token string, had map[string]string) (Pulled, error) {
	var got Pulled
	if err := h.need(name); err != nil {
		return got, err
	}
	to, conf, env, err := h.remote(ctx, url, user, token)
	if err != nil {
		return got, err
	}
	unlock, err := h.lock(name)
	if err != nil {
		return got, err
	}
	defer unlock()
	p := h.path(name)
	if err := h.dropPullRefs(ctx, p); err != nil {
		return got, err
	}
	defer func() { _ = h.dropPullRefs(context.WithoutCancel(ctx), p) }()

	// What comes in is checked like a push, and a redirect isn't
	// followed: the token would go along.
	conf = append(conf, "http.followRedirects", "false")
	env = append(env, "GIT_CONFIG_PARAMETERS="+configParams(append(conf, checkIncoming...)...))
	err = h.execBox(ctx, box{write: []string{p}}.reaching(to), p, nil, &limitWriter{n: 64 << 10}, env, "fetch", "-q", "--no-tags", "--no-write-fetch-head", "--", to,
		"+refs/heads/*:"+pullRefs+"heads/*", "+refs/tags/*:"+pullRefs+"tags/*")
	if err != nil {
		return got, pullError(err, Place(url))
	}

	out, err := h.run(ctx, p, refsLimit, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/heads", "refs/tags", strings.TrimSuffix(pullRefs, "/"))
	if err != nil {
		return got, err
	}
	here, there := map[string]string{}, map[string]string{}
	for _, f := range records(out, 2) {
		if rest, ok := strings.CutPrefix(f[0], pullRefs); ok {
			there["refs/"+rest] = f[1]
		} else {
			here[f[0]] = f[1]
		}
	}
	got.There = there
	fixed := func(ref string) bool { // may not be rewritten
		def, err := h.DefaultBranch(ctx, name)
		return err != nil || ref == "refs/heads/"+def || h.protect(ctx, p) == ProtectAll
	}
	var script bytes.Buffer
	for ref, sha := range there {
		old, have := here[ref]
		switch {
		case !have:
			script.WriteString("create " + ref + " " + sha + "\n")
		case old == sha || strings.HasPrefix(ref, "refs/heads/") && h.isAncestor(ctx, p, sha, old):
			continue // the same, or this server is ahead
		case strings.HasPrefix(ref, "refs/heads/") && (h.isAncestor(ctx, p, old, sha) || had[ref] == old && !fixed(ref)):
			script.WriteString("update " + ref + " " + sha + " " + old + "\n")
		default:
			got.Held = append(got.Held, ref)
			continue
		}
		got.Moved = append(got.Moved, ref)
	}
	sort.Strings(got.Moved)
	sort.Strings(got.Held)
	if script.Len() > 0 {
		if err := h.execIn(ctx, p, &script, &limitWriter{n: 4096}, nil, "update-ref", "--stdin"); err != nil {
			return Pulled{}, err
		}
	}
	return got, nil
}

// RemoteRefs asks what branches and tags the copy at url has, fetching
// nothing.
func (h *Host) RemoteRefs(ctx context.Context, name, url, user, token string) (map[string]string, error) {
	if err := h.need(name); err != nil {
		return nil, err
	}
	to, conf, env, err := h.remote(ctx, url, user, token)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p := h.path(name)
	out := &limitWriter{n: refsLimit}
	env = append(env, "GIT_CONFIG_PARAMETERS="+configParams(append(conf, "http.followRedirects", "false")...))
	if err := h.execBox(ctx, box{read: []string{p}}.reaching(to), p, nil, out, env, "ls-remote", "-q", "--refs", "--heads", "--tags", "--", to); err != nil {
		return nil, pullError(err, Place(url))
	}
	refs := map[string]string{}
	for _, line := range strings.Split(out.buf.String(), "\n") {
		if sha, ref, ok := strings.Cut(line, "\t"); ok {
			refs[ref] = sha
		}
	}
	return refs, nil
}

func (h *Host) isAncestor(ctx context.Context, p, old, new string) bool {
	out, err := h.run(ctx, p, 4096, "merge-base", old, new)
	return err == nil && strings.TrimSpace(string(out)) == old
}

// dropPullRefs removes what a fetch from GitHub left to compare.
func (h *Host) dropPullRefs(ctx context.Context, p string) error {
	out, err := h.run(ctx, p, refsLimit, "for-each-ref", "--format=%(refname)", strings.TrimSuffix(pullRefs, "/"))
	if err != nil {
		return err
	}
	var script bytes.Buffer
	for _, ref := range strings.Fields(string(out)) {
		script.WriteString("delete " + ref + "\n")
	}
	if script.Len() == 0 {
		return nil
	}
	return h.execIn(ctx, p, &script, &limitWriter{n: 4096}, nil, "update-ref", "--stdin")
}

func pullError(err error, place string) error {
	var e *Error
	if !errors.As(err, &e) || e.Kind != Failed {
		return err
	}
	switch low := strings.ToLower(e.stderr); {
	case strings.Contains(low, "authentication failed") || strings.Contains(low, "invalid username") || strings.Contains(low, "could not read username") || strings.Contains(low, "403") || strings.Contains(low, "permission"):
		return Errf(CodePullDenied, "%s refused the token: it needs read access to this repository's contents", place)
	case strings.Contains(low, "not found") || strings.Contains(low, "404"):
		return Errf(CodePullNoRepo, "%s has no such repository, or the token can't see it", place)
	case strings.Contains(low, "could not resolve") || strings.Contains(low, "failed to connect") || strings.Contains(low, "timed out"):
		return Errf(CodePullReach, "%s couldn't be reached", place)
	case strings.Contains(low, "fsck") || strings.Contains(low, "bad object"):
		return Errf(CodePullDamaged, "What %s sent didn't pass git's checks, so nothing was brought in", place)
	}
	return Errf(CodePull, "git couldn't fetch from %s (the gateway's log has git's words)", place)
}
