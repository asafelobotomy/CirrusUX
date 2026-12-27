package passwords

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
)

// Fetcher is the middle part of a run. It needs no rights: only the tool,
// the network, and Run, its own folder in memory.
type Fetcher struct {
	Tool string
	Run  string
	// Recipients are the age public keys the copy is encrypted to.
	Recipients []string
	Now        func() time.Time

	// hide is what must never be in what is shown.
	hide     []string
	env      []string
	signedIn bool // set by Connect
}

const (
	maxList = 256 << 20 // one vault's items
	// archiveVar is the variable the tool reads the page's password from.
	archiveVar = "CIRRUS_ARCHIVE_PASSWORD"
)

var recipientRe = regexp.MustCompile(`^age1[0-9a-z]{50,}$`)

// Fetch makes the encrypted copy and says how it went, for Keep.
func (f *Fetcher) Fetch(ctx context.Context) error {
	last := result{}
	err := f.fetch(ctx, &last)
	last.OK = err == nil
	if err != nil {
		os.Remove(filepath.Join(f.Run, copyFile))
		last = result{Last: Last{Error: err.Error()}}
	}
	return errors.Join(err, writeResult(f.Run, last))
}

// result is what a run leaves for Keep.
type result struct {
	Last
	// Counts are the items in each vault, by its ID.
	Counts map[string]int `json:"perVault,omitempty"`
}

func writeResult(run string, r result) error {
	return fsutil.WriteJSON(filepath.Join(run, resultFile), r, 0o600)
}

func (f *Fetcher) fetch(ctx context.Context, last *result) error {
	handed := filepath.Join(f.Run, handedFile)
	b, err := os.ReadFile(handed)
	if rerr := os.Remove(handed); err != nil || rerr != nil {
		return errors.New("the token wasn't handed over")
	}
	token := string(b)
	f.hide = []string{token}
	if len(f.Recipients) == 0 {
		return errors.New("there is no public key to encrypt to")
	}
	for _, r := range f.Recipients {
		if !recipientRe.MatchString(r) {
			return errors.New("the key to encrypt to isn't an age public key")
		}
	}
	f.setEnv()
	if _, _, err := f.tool(ctx, []string{"PROTON_PASS_PERSONAL_ACCESS_TOKEN=" + token}, "login"); err != nil {
		return fmt.Errorf("signing in to Proton Pass: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_, _, _ = f.tool(ctx, nil, "logout")
	}()

	vaults, err := f.vaults(ctx)
	if err != nil {
		return err
	}
	last.Vaults, last.Counts = len(vaults), map[string]int{}
	lists := make([][]byte, len(vaults))
	for i, v := range vaults {
		out, n, err := f.items(ctx, v)
		if err != nil {
			return fmt.Errorf("reading vault %d of %d: %v", i+1, len(vaults), err)
		}
		lists[i], last.Items = out, last.Items+n
		if v.id != "" {
			last.Counts[v.id] = n
		}
	}
	if last.Items == 0 {
		return errors.New("the vaults this token may read are empty")
	}
	// The page is for people, and the only way to get the attachments. A
	// copy without it still has every item, so it is kept and says so.
	page, password := filepath.Join(f.Run, "archive.html"), rand.Text()
	_, said, err := f.tool(ctx, []string{archiveVar + "=" + password}, "export", "archive", "--include-attachments",
		"--encrypt", "--password-env="+archiveVar, "--output="+page)
	switch {
	case err != nil:
		os.Remove(page)
		page = ""
		last.Missing = "The attachments and the page for reading: " + err.Error()
	case skippedRe.MatchString(said):
		last.Missing = "Some attachments: " + f.clean(said)
	}
	return f.encrypt(ctx, vaults, lists, page, password)
}

// setEnv is what the tool gets, and nothing of ours. What it keeps between
// commands is in memory, encrypted with a key only this run knows, and gone
// after it.
func (f *Fetcher) setEnv() {
	f.env = []string{"PATH=/usr/bin:/bin", "HOME=" + f.Run, "TMPDIR=" + f.Run, "LANG=C.UTF-8",
		"PROTON_PASS_SESSION_DIR=" + filepath.Join(f.Run, "session"),
		"PROTON_PASS_KEY_PROVIDER=env", "PROTON_PASS_ENCRYPTION_KEY=" + rand.Text(),
		// Only a token made for an AI agent needs to say why.
		"PROTON_PASS_AGENT_REASON=Nightly backup by CirrusUX"}
}

var skippedRe = regexp.MustCompile(`(?i)(attachment.*(skip|fail)|(skip|fail).*attachment)`)

// vault is one line of the tool's list, with all it said.
type vault struct {
	raw        json.RawMessage
	args, name string
	// id is the vault's own, if the tool gives a proper one. The share ID
	// is no use for telling vaults apart: each token has another.
	id string
}

var idRe = regexp.MustCompile(`^[A-Za-z0-9_=-]{8,200}$`)

func (f *Fetcher) vaults(ctx context.Context) ([]vault, error) {
	out, _, err := f.tool(ctx, nil, "vault", "list", "--output=json")
	if err != nil {
		return nil, fmt.Errorf("listing the vaults: %v", err)
	}
	var l struct{ Vaults []json.RawMessage }
	if json.Unmarshal(out, &l) != nil || l.Vaults == nil {
		return nil, errors.New("Proton's tool listed the vaults in a way CirrusUX doesn't know")
	}
	if len(l.Vaults) == 0 {
		return nil, errors.New("this token may read no vault yet. Give it access to one in Proton Pass")
	}
	names := map[string]bool{}
	var vs []vault
	for _, raw := range l.Vaults {
		var v struct {
			Name    string
			ShareID string `json:"share_id"`
			VaultID string `json:"vault_id"`
		}
		if json.Unmarshal(raw, &v) != nil {
			return nil, errors.New("Proton's tool listed a vault in a way CirrusUX doesn't know")
		}
		arg := "--share-id=" + v.ShareID
		if !idRe.MatchString(v.ShareID) {
			// By name, then, which must say which one.
			if v.Name == "" || names[v.Name] {
				return nil, errors.New("two vaults have the same name. Rename one in Proton Pass")
			}
			names[v.Name] = true
			arg = "--vault-name=" + v.Name
		}
		if !idRe.MatchString(v.VaultID) {
			v.VaultID = ""
		}
		vs = append(vs, vault{raw, arg, v.Name, v.VaultID})
	}
	return vs, nil
}

func (f *Fetcher) items(ctx context.Context, v vault) ([]byte, int, error) {
	out, _, err := f.tool(ctx, nil, "item", "list", v.args, "--output=json", "--show-secrets")
	if err != nil {
		return nil, 0, err
	}
	var l struct{ Items []json.RawMessage }
	if json.Unmarshal(out, &l) != nil || l.Items == nil {
		return nil, 0, errors.New("Proton's tool listed the items in a way CirrusUX doesn't know")
	}
	return out, len(l.Items), nil
}

const readme = `A copy of what was in Proton Pass, made by CirrusUX on %s.
Everything here is readable. Delete it when you are done.

vaults/        Every item of each vault, as Proton's tool gives it (JSON).
archive.html   The same as a page: open it in a browser. It asks for the
               password in archive-password.txt. Attachments are in it.
`

// encrypt writes the copy: a tar that goes straight into age, so its
// readable form exists nowhere but in the pipe between them.
func (f *Fetcher) encrypt(ctx context.Context, vaults []vault, lists [][]byte, page, password string) error {
	args := []string{"-o", filepath.Join(f.Run, copyFile)}
	for _, r := range f.Recipients {
		args = append(args, "-r", r)
	}
	cmd := exec.CommandContext(ctx, "age", args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + f.Run}
	var said bytes.Buffer
	cmd.Stderr = &said
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting age: %v", err)
	}
	werr := f.pack(in, vaults, lists, page, password)
	if werr != nil {
		_ = cmd.Process.Kill() // what it has so far mustn't pass for whole
	}
	in.Close()
	if err := cmd.Wait(); werr == nil && err != nil {
		return fmt.Errorf("encrypting the copy: %s", cmp.Or(f.clean(said.String()), err.Error()))
	}
	return werr
}

func (f *Fetcher) pack(w io.Writer, vaults []vault, lists [][]byte, page, password string) error {
	now := f.Now()
	t := tar.NewWriter(w)
	add := func(name string, size int64, r io.Reader) error {
		if err := t.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: size, ModTime: now}); err != nil {
			return err
		}
		_, err := io.Copy(t, r)
		return err
	}
	text := func(name string, b []byte) error { return add(name, int64(len(b)), bytes.NewReader(b)) }
	if err := text("README.txt", fmt.Appendf(nil, readme, now.Format("2 January 2006 at 15:04"))); err != nil {
		return err
	}
	for i, v := range vaults {
		b, err := json.Marshal(map[string]json.RawMessage{"vault": v.raw, "list": lists[i]})
		if err != nil {
			return err
		}
		if err := text("vaults/"+strconv.Itoa(i+1)+".json", b); err != nil {
			return err
		}
	}
	if page != "" {
		file, err := os.Open(page)
		if err != nil {
			return err
		}
		defer file.Close()
		fi, err := file.Stat()
		if err != nil {
			return err
		}
		if err := add("archive.html", fi.Size(), file); err != nil {
			return err
		}
		if err := text("archive-password.txt", []byte(password+"\n")); err != nil {
			return err
		}
	}
	return t.Close()
}

// tool runs Proton's tool and returns what it printed and what it said.
// Its errors hold the last line of that, without the token.
func (f *Fetcher) tool(ctx context.Context, env []string, args ...string) (out []byte, said string, err error) {
	cmd := exec.CommandContext(ctx, f.Tool, args...)
	cmd.Env, cmd.Dir = append(env, f.env...), f.Run
	cmd.WaitDelay = 5 * time.Second
	o, e := &limited{max: maxList}, &limited{max: 1 << 20}
	cmd.Stdout, cmd.Stderr = o, e
	err = cmd.Run()
	switch {
	case ctx.Err() != nil:
		err = errors.New("it took too long")
	case err != nil:
		err = errors.New(cmp.Or(f.clean(e.b.String()), err.Error()))
	case o.over:
		err = errors.New("there is more in it than CirrusUX can take")
	}
	return o.b.Bytes(), e.b.String(), err
}

// clean is the last line of what a tool said, fit to show.
func (f *Fetcher) clean(s string) string {
	for _, h := range f.hide {
		s = strings.ReplaceAll(s, h, "…")
	}
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return oneLine(lines[len(lines)-1])
}

var escapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, escapeRe.ReplaceAllString(s, ""))
	if r := []rune(strings.TrimSpace(s)); len(r) > 300 {
		return string(r[:300]) + "…"
	}
	return strings.TrimSpace(s)
}

// limited keeps up to max bytes and remembers if there were more.
type limited struct {
	b    bytes.Buffer
	max  int
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	room := max(l.max-l.b.Len(), 0)
	l.over = l.over || len(p) > room
	l.b.Write(p[:min(room, len(p))])
	return len(p), nil
}
