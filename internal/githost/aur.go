package githost

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/aur"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/sshsig"
)

// AUR packages (docs/BUILDS.md "AUR packages"). A build leaves the files
// of each beside its release, and AurWork compares them with what the AUR
// has and pushes them there as one commit. The AUR's own copy is read over
// HTTPS with no key; only the push signs in, and only to the AUR's own
// host key.

const (
	aurRead  = "https://aur.archlinux.org/"
	aurWrite = "ssh://aur@aur.archlinux.org/"
	aurHost  = "aur.archlinux.org"
	// aurBranch is the only branch the AUR takes.
	aurBranch = "refs/heads/master"
	aurFiles  = "aur-"
)

// aurHostKey is the AUR's Ed25519 host key, whose fingerprint is
// SHA256:RFzBCUItH9LZS0cKB5UE6ceAYhBD5C8GeOBip8Z11+4. Tests change it.
var aurHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEuBKrPzbawxA/k2g6NcyV5jmqwJ2s+zpgZGZ7tpLIcN"

// AurPackage is one AUR package of a release.
type AurPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// How it was submitted, if it was: when, by whom, as which commit.
	Submitted *time.Time `json:"submitted,omitempty"`
	Who       string     `json:"who,omitempty"`
	Commit    string     `json:"commit,omitempty"`
}

func (r Release) aurIndex(pkg string) int {
	return slices.IndexFunc(r.Aur, func(p AurPackage) bool { return p.Name == pkg })
}

func (h *Host) aurPath(name, id, pkg string) string {
	return filepath.Join(h.releasePath(name, id), aurFiles+pkg+".json")
}

// AddAurPackage keeps a package's files with a release. One that is there
// is left as it is, as a release's files are; added says which it was.
func (h *Host) AddAurPackage(name, id, pkg string, files map[string][]byte) (added bool, err error) {
	if !aur.ValidName(pkg) {
		return false, Errf(CodeAurFiles, "%q can't be the name of an AUR package", pkg)
	}
	if why := aur.CheckFiles(files); why != "" {
		return false, Errf(CodeAurFiles, "The AUR package %s can't be kept: %s", pkg, why)
	}
	_, err = h.ChangeRelease(name, id, func(r *Release) error {
		if r.aurIndex(pkg) >= 0 {
			return nil
		}
		if err := fsutil.WriteJSON(h.aurPath(name, id, pkg), files, 0o600); err != nil {
			return errSaving("the AUR package", err)
		}
		added = true
		r.Aur = append(r.Aur, AurPackage{Name: pkg, Version: aur.ReadInfo(string(files[".SRCINFO"])).Version()})
		return nil
	})
	return added && err == nil, err
}

// AurFiles are the files of a release's package.
func (h *Host) AurFiles(name, id, pkg string) (map[string][]byte, error) {
	r, err := h.Release(name, id)
	if err != nil {
		return nil, err
	}
	if r.aurIndex(pkg) < 0 {
		return nil, Errf(CodeNoAur, "The release %s has no AUR package called %s", r.Tag, pkg)
	}
	var files map[string][]byte
	raw, err := os.ReadFile(h.aurPath(name, id, pkg))
	if err != nil || json.Unmarshal(raw, &files) != nil {
		return nil, Errf(CodeNoAur, "The files of the AUR package %s can't be read", pkg)
	}
	return files, nil
}

// AurSubmitted notes on a release that a package was submitted.
func (h *Host) AurSubmitted(name, id, pkg, who, commit string) error {
	_, err := h.ChangeRelease(name, id, func(r *Release) error {
		i := r.aurIndex(pkg)
		if i < 0 {
			return Errf(CodeNoAur, "The release %s has no AUR package called %s", r.Tag, pkg)
		}
		now := h.now().UTC()
		r.Aur = slices.Clone(r.Aur)
		r.Aur[i].Submitted, r.Aur[i].Who, r.Aur[i].Commit = &now, who, commit
		return nil
	})
	return err
}

// AurWork is a package's repository on the AUR, fetched for a moment,
// with the new files put beside it.
type AurWork struct {
	h    *Host
	pkg  string
	dir  string
	tree string
	// Base is the AUR's newest commit, "" for a package that isn't there.
	Base string
	// Same: the AUR has these very files already.
	Same bool
}

// Aur fetches a package from the AUR, puts files beside it and calls do.
func (h *Host) Aur(ctx context.Context, pkg string, files map[string][]byte, do func(*AurWork) error) error {
	if !aur.ValidName(pkg) {
		return Errf(CodeAurFiles, "%q can't be the name of an AUR package", pkg)
	}
	dir, err := os.MkdirTemp(h.Dir, ".tmp-aur-*")
	if err != nil {
		return errSaving("a copy of the AUR's package", err)
	}
	defer os.RemoveAll(dir)
	if _, err := h.run(ctx, dir, 4096, "init", "--bare", "-q", "."); err != nil {
		return err
	}
	from := h.aurAddress(aurRead + pkg + ".git")
	env := []string{"GIT_CONFIG_PARAMETERS=" + configParams("credential.helper", "", "http.followRedirects", "false")}
	// Every branch, since asking for one that isn't there is an error.
	if err := h.execBox(ctx, box{write: []string{dir}}.reaching(from), dir, nil, &limitWriter{n: 64 << 10}, env,
		"fetch", "-q", "--no-tags", from, "+refs/heads/*:refs/heads/*"); err != nil {
		return aurError(err, pkg)
	}
	w := &AurWork{h: h, pkg: pkg, dir: dir}
	var old []byte // the AUR's tree
	if out, err := h.run(ctx, dir, 4096, "for-each-ref", "--format=%(objectname)", aurBranch); err != nil {
		return err
	} else if w.Base = strings.TrimSpace(string(out)); w.Base != "" {
		if old, err = h.run(ctx, dir, 4096, "rev-parse", w.Base+"^{tree}"); err != nil {
			return err
		}
	}
	if w.tree, err = h.flatTree(ctx, dir, files); err != nil {
		return err
	}
	w.Same = strings.TrimSpace(string(old)) == w.tree
	return do(w)
}

// flatTree writes files, none in a folder, as one tree.
func (h *Host) flatTree(ctx context.Context, dir string, files map[string][]byte) (string, error) {
	var list bytes.Buffer
	for name, content := range files {
		blob := limitWriter{n: 4096}
		if err := h.execIn(ctx, dir, bytes.NewReader(content), &blob, nil, "hash-object", "-w", "--stdin"); err != nil {
			return "", err
		}
		fmt.Fprintf(&list, "%s blob %s\t%s\x00", editMode, strings.TrimSpace(blob.buf.String()), name)
	}
	tree := limitWriter{n: 4096}
	err := h.execIn(ctx, dir, &list, &tree, nil, "mktree", "-z")
	return strings.TrimSpace(tree.buf.String()), err
}

// Info is the .SRCINFO the AUR has now, nil for a new package.
func (w *AurWork) Info(ctx context.Context) (*aur.Info, error) {
	if w.Base == "" {
		return nil, nil
	}
	out, err := w.h.run(ctx, w.dir, 1<<20, "cat-file", "blob", w.Base+":.SRCINFO")
	if err != nil {
		return nil, err
	}
	i := aur.ReadInfo(string(out))
	return &i, nil
}

// emptyTree is git's name for a tree with nothing in it.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// Diff is what the new files change.
func (w *AurWork) Diff(ctx context.Context) ([]FileDiff, bool, error) {
	from := w.Base
	if from == "" {
		from = emptyTree
	}
	out := &capWriter{n: diffBytes + 1<<20}
	if err := w.h.exec(ctx, w.dir, out, nil, "-c", "core.quotePath=false", "diff", "--patch", "--no-renames", "--no-color", "--no-ext-diff", from, w.tree); err != nil {
		return nil, false, err
	}
	files, cut := parsePatch(out.buf.Bytes(), diffFiles, diffBytes)
	return files, cut || out.over, nil
}

// Push submits the new files as one commit by a, signing in with key,
// which stays in memory. It never forces: a package that changed on the
// AUR meanwhile is left as it is.
func (w *AurWork) Push(ctx context.Context, a Author, message string, key ed25519.PrivateKey) (string, error) {
	if err := a.valid(); err != nil {
		return "", err
	}
	h := w.h
	commit, err := h.commitTree(ctx, w.dir, w.tree, w.Base, message+"\n", a, nil)
	if err != nil {
		return "", err
	}
	to := h.aurAddress(aurWrite + w.pkg + ".git")
	b := box{write: []string{w.dir}}.reaching(to)
	var env []string
	if !filepath.IsAbs(to) {
		if _, err := exec.LookPath("ssh"); err != nil {
			return "", Errf(CodeAurReach, "OpenSSH isn't installed on the gateway's machine, and the AUR takes packages over SSH only")
		}
		b.ports = []uint16{53, 22}
		known := filepath.Join(w.dir, "aur-known-hosts")
		if err := os.WriteFile(known, []byte(aurHost+" "+aurHostKey+"\n"), 0o600); err != nil {
			return "", errSaving("what ssh needs", err)
		}
		offer, done := context.WithCancel(ctx)
		defer done()
		id, err := sshsig.HandOver(offer, w.dir, key)
		if err != nil {
			return "", errSaving("what ssh needs", err)
		}
		env = []string{"GIT_SSH_VARIANT=ssh", "GIT_SSH_COMMAND=" + aurSSH(id, known)}
	}
	err = h.execBox(ctx, b, w.dir, nil, &limitWriter{n: 64 << 10}, env, "push", "--porcelain", "--no-verify", to, commit+":"+aurBranch)
	return commit, aurError(err, w.pkg)
}

// aurSSH is the ssh git runs: this key and this host key, no settings or
// agent of anyone's, and nothing asked.
func aurSSH(id, known string) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	args := []string{"ssh", "-F", "/dev/null", "-i", quote(id)}
	for _, o := range []string{"IdentitiesOnly=yes", "IdentityAgent=none", "BatchMode=yes", "ConnectTimeout=20", "StrictHostKeyChecking=yes",
		"HostKeyAlgorithms=ssh-ed25519", "GlobalKnownHostsFile=/dev/null", `UserKnownHostsFile="` + known + `"`} {
		args = append(args, "-o", quote(o))
	}
	return strings.Join(args, " ")
}

// aurAddress is addr, or the folder that stands in for it in a test.
func (h *Host) aurAddress(addr string) string {
	for prefix, dir := range h.Stand {
		if rest, ok := strings.CutPrefix(addr, prefix); ok {
			return dir + rest
		}
	}
	return addr
}

// aurSaysRe finds the reason the AUR's own check gives for refusing.
var aurSaysRe = regexp.MustCompile(`(?m)^remote: (?:error|fatal): ([ -~]{1,300})`)

func aurError(err error, pkg string) error {
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeGit {
		return err
	}
	low := strings.ToLower(e.stderr)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(low, w) })
	}
	says := ""
	if m := aurSaysRe.FindStringSubmatch(e.stderr); m != nil {
		says = strings.TrimSpace(m[1])
	}
	switch {
	case has("maintenance"):
		return Errf(CodeAurReach, "The AUR is down for maintenance. Nothing was submitted. Try again later")
	case has("host key verification failed", "host identification has changed"):
		return Errf(CodeAurHostKey, "The server that answered for the AUR isn't the one CirrusUX knows, so nothing was sent")
	case has("could not resolve", "couldn't resolve", "failed to connect", "timed out", "connection refused", "network is unreachable", "connection reset", "connection closed", "returned error: 5"):
		return Errf(CodeAurReach, "The AUR couldn't be reached. Nothing was submitted. Try again later")
	case has("permission denied (publickey"):
		return Errf(CodeAurDenied, "The AUR doesn't know this server's key. Add it to your AUR account first")
	case has("permission denied"):
		return Errf(CodeAurDenied, "Your AUR account doesn't maintain %s", pkg)
	case has("non-fast-forward", "fetch first", "updates were rejected"):
		return Errf(CodeAurMoved, "%s changed on the AUR meanwhile. Nothing was overwritten. Compare it again", pkg)
	case says != "":
		return Errf(CodeAurRefused, "The AUR refused %s: %s", pkg, says)
	}
	return Errf(CodeAurRefused, "Git couldn't exchange %s with the AUR (the gateway's log has git's words)", pkg)
}
