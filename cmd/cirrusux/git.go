package main

import (
	"bufio"
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Git with the tool's sign-in. Git is told to ask this tool for the
// password of the server's address; the tool gets it a pass that works for
// git only and for an hour. No other helper is asked or told.

type gitPass struct {
	Username string    `json:"username"`
	Password string    `json:"password"`
	Expires  time.Time `json:"expires"`
	URL      string    `json:"url"` // where clones come from
}

func (c *client) gitPass() (gitPass, error) {
	var p gitPass
	err := c.call(context.Background(), "POST", "/api/cli/git", nil, &p)
	if err == nil {
		var u *url.URL
		if u, err = panelURL(p.URL); err == nil {
			p.URL = u.String()
		}
	}
	return p, err
}

// gitConfig is what git needs to know to use the server, in the order it
// has to be set. A setting that comes twice has two values.
func (t *tool) gitConfig(c *client, base string) ([][2]string, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	helper := "credential." + base + ".helper"
	conf := [][2]string{
		{helper, ""}, // forget the helpers named before, so none keeps the pass
		{helper, "!" + quote(filepath.ToSlash(exe)) + " git-credential"},
	}
	if c.Fingerprint != "" && c.URL == base {
		file, err := t.keepCertificate(c)
		if err != nil {
			return nil, err
		}
		conf = append(conf, [2]string{"http." + base + "/.sslCAInfo", filepath.ToSlash(file)})
	}
	return conf, nil
}

// keepCertificate saves the certificate that was accepted at login where
// git can check the server against it.
func (t *tool) keepCertificate(c *client) (string, error) {
	if t.dir == "" {
		return "", errors.New("there is no home folder to keep the server's certificate in")
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", err
	}
	cert, err := c.certificate()
	if err != nil {
		return "", err
	}
	file := filepath.Join(t.dir, "cirrusux", "certificates", strings.NewReplacer(":", "_", "[", "", "]", "").Replace(u.Host)+".pem")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return "", err
	}
	return file, os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}), 0o600)
}

func git(t *tool, args []string) error {
	if len(args) != 1 || args[0] != "setup" && args[0] != "remove" {
		return usagef("use it as: cirrusux git setup|remove")
	}
	name, s, err := t.pick()
	if err != nil {
		return err
	}
	if args[0] == "remove" {
		base := s.URL
		if s.Git != "" {
			base = s.Git
		}
		fmt.Fprintf(t.err, "Git on this computer won't use this tool for %s any more. Clones made with cirrusux repos clone still do.\n", base)
		if err := t.confirm(""); err != nil {
			return err
		}
		if err := t.forget("credential." + base + ".helper"); err != nil {
			return err
		}
		return t.forget("http." + base + "/.sslCAInfo")
	}
	c := newClient(s)
	p, err := c.gitPass()
	if err != nil {
		return err
	}
	fmt.Fprintf(t.err, "Git on this computer will sign in to %s with this tool. That goes into your own git settings (git config --global).\n", p.URL)
	if err := t.confirm(""); err != nil {
		return err
	}
	if err := t.keepGitURL(name, p.URL); err != nil {
		return err
	}
	conf, err := t.gitConfig(c, p.URL)
	if err != nil {
		return err
	}
	for _, kv := range conf {
		if err := t.forget(kv[0]); err != nil {
			return err
		}
	}
	for _, kv := range conf {
		if _, err := t.runGit("config", "--global", "--add", kv[0], kv[1]); err != nil {
			return err
		}
	}
	fmt.Fprintln(t.err, "Done.")
	return nil
}

// forget takes a setting out of the person's git settings.
func (t *tool) forget(key string) error {
	_, err := t.runGit("config", "--global", "--unset-all", key)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 5 {
		return nil // it wasn't there
	}
	return err
}

// runGit runs git and returns what it printed, without the last newline.
func (t *tool) runGit(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var errs strings.Builder
	cmd.Stderr = &errs
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("git isn't installed on this computer")
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %w %s", args[0], err, strings.TrimSpace(errs.String()))
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// gitCredential is what git runs for a password (gitcredentials(7)). It
// says nothing about an address that isn't one of ours.
func gitCredential(t *tool, args []string) error {
	if len(args) != 1 {
		return usagef("git runs this by itself, after cirrusux git setup")
	}
	if args[0] != "get" {
		return nil // store and erase: there is nothing to keep
	}
	ask := map[string]string{}
	for in := bufio.NewScanner(io.LimitReader(t.in, 64<<10)); in.Scan() && in.Text() != ""; {
		k, v, _ := strings.Cut(in.Text(), "=")
		ask[k] = v
	}
	want, err := panelURL(ask["protocol"] + "://" + ask["host"])
	if err != nil {
		return nil
	}
	s, ok, err := t.serverAt(want.String())
	if err != nil || !ok {
		return err
	}
	p, err := newClient(s).gitPass()
	if err != nil {
		fmt.Fprintln(t.out, "quit=1") // so git doesn't ask for a password instead
		return err
	}
	if p.URL != want.String() && s.URL != want.String() {
		return nil
	}
	if strings.ContainsAny(p.Username+p.Password, "\r\n\x00") {
		return errors.New("the panel's answer isn't readable")
	}
	fmt.Fprintf(t.out, "username=%s\npassword=%s\npassword_expiry_utc=%d\n", p.Username, p.Password, p.Expires.Unix())
	return nil
}

// serverAt is the server whose panel, or whose clones, are at an address.
func (t *tool) serverAt(at string) (server, bool, error) {
	if _, s, err := t.pick(); err == nil && (s.URL == at || s.Git == at || t.getenv("CIRRUSUX_TOKEN") != "") {
		return s, true, nil
	}
	set, err := t.load()
	if err != nil {
		return server{}, false, err
	}
	for _, s := range set.Servers {
		if s.URL == at || s.Git == at {
			s, err := t.withKey(s)
			return s, err == nil, err
		}
	}
	return server{}, false, nil
}

// keepGitURL notes where a server's clones come from, when that isn't the
// panel's own address, so a password asked for there finds the server.
func (t *tool) keepGitURL(name, base string) error {
	if t.getenv("CIRRUSUX_TOKEN") != "" && !t.flags.on("server") {
		return nil
	}
	set, err := t.load()
	if err != nil {
		return err
	}
	s, ok := set.Servers[name]
	if !ok || s.Git == base || s.Git == "" && s.URL == base {
		return nil
	}
	if s.Git = base; base == s.URL {
		s.Git = ""
	}
	set.Servers[name] = s
	return t.save(set)
}
