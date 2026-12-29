package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const loginWait = 10 * time.Minute

// login lets this computer in: through the browser, or with a key made in
// the panel.
func login(t *tool, args []string) error {
	if len(args) != 1 {
		return usagef("use it as: cirrusux login ADDRESS")
	}
	addr, err := panelURL(args[0])
	if err != nil {
		return usagef("%v", err)
	}
	s := server{URL: addr.String(), Fingerprint: plainHex(t.flags["fingerprint"])}
	set, err := t.load()
	if err != nil {
		return err
	}
	if err := t.canKeep(); err != nil {
		return err
	}
	in := bufio.NewReader(t.in)
	if err := t.probe(&s, in); err != nil {
		return err
	}
	if t.flags.on("key") {
		line, err := in.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if s.Key = strings.TrimSpace(line); s.Key == "" {
			return usagef("--key reads the key from standard input, and there was none")
		}
	} else if s.Key, err = t.browserKey(s); err != nil {
		return err
	}
	var me struct{ Server string }
	if err := newClient(s).call(context.Background(), "GET", "/api/me", nil, &me); err != nil {
		return err
	}
	old, had := set.Servers[addr.Host]
	if had {
		if old, err = t.withKey(old); err != nil {
			old.Key = "" // it ends by itself once it isn't used
		}
	}
	s.Git, s.Name = old.Git, me.Server
	kept, err := t.keep(s)
	if err != nil {
		_ = newClient(s).call(context.Background(), "DELETE", "/key", nil, nil) // it has nowhere to go
		return err
	}
	set.Servers[addr.Host], set.Use = kept, addr.Host
	if err := t.save(set); err != nil {
		return err
	}
	if s.Fingerprint != "" {
		// Clones made before check the server against this file.
		if _, err := t.keepCertificate(newClient(s)); err != nil {
			return err
		}
	}
	if had && old.Key != s.Key && !t.leave(old, s.Fingerprint) {
		fmt.Fprintln(t.err, "The key this computer had before couldn't be removed. It works until it ends, or until you remove it in the panel (Settings, Command line).")
	}
	fmt.Fprintf(t.err, "Signed in to %s. Try: cirrusux status\n", clean(me.Server))
	return nil
}

// leave removes the key this computer had for a server before it signed in
// again, which has no more use. A key that is gone already is as good; one
// that can't be read here, or that the panel still has, is not.
func (t *tool) leave(old server, fingerprint string) bool {
	if old.Key == "" {
		return false
	}
	old.Fingerprint = fingerprint
	err := newClient(old).call(context.Background(), "DELETE", "/key", nil, nil)
	var e exitError
	return err == nil || errors.As(err, &e) && e.code == exitSignin
}

// probe sees that a CirrusUX that knows this tool answers at the address.
// A certificate no authority vouches for is shown, to be compared.
func (t *tool) probe(s *server, in *bufio.Reader) error {
	err := newClient(*s).call(context.Background(), "GET", "/api/me", nil, nil)
	var bad *tls.CertificateVerificationError
	if s.Fingerprint == "" && errors.As(err, &bad) && len(bad.UnverifiedCertificates) > 0 {
		sum := sha256.Sum256(bad.UnverifiedCertificates[0].Raw)
		fp := fmt.Sprintf("%x", sum)
		fmt.Fprintf(t.err, "No authority vouches for this server's certificate (%v).\nIts fingerprint is\n  %s\nThe panel shows the right one at this address, under Settings, Command line.\n", bad.Err, shownHex(fp))
		if !t.canAsk() {
			return usagef("compare the fingerprint, then add --fingerprint with it")
		}
		fmt.Fprint(t.err, "Are they the same? [y/N] ")
		if !yes(in) {
			return errors.New("not signed in")
		}
		s.Fingerprint = fp
		err = newClient(*s).call(context.Background(), "GET", "/api/me", nil, nil)
	}
	var e exitError
	if errors.As(err, &e) && e.code == exitSignin {
		return nil // as it should: there is no key yet
	}
	if err == nil || errors.As(err, &e) {
		return errors.New("the panel there doesn't know this tool. Upgrade CirrusUX first")
	}
	return err
}

func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// browserKey opens the panel's page for letting this computer in, waits
// for the browser to come back with a code, and swaps that for a key.
func (t *tool) browserKey(s server) (string, error) {
	name := t.flags["name"]
	if name == "" {
		name, _ = os.Hostname()
	}
	if name == "" {
		name = "computer"
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	state, verifier := random(), random()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"port": {strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)}, "state": {state}, "name": {name}, "challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}
	page := s.URL + "/cli/signin?" + q.Encode()

	type answer struct{ code, problem string }
	got := make(chan answer, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/callback" || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "Go back to the terminal. You can close this page.")
		select {
		case got <- answer{q.Get("code"), q.Get("error")}:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx) // after the page has been sent
	}()

	fmt.Fprintf(t.err, "Open this page on this computer to let it in:\n  %s\n", page)
	if err := t.browse(page); err != nil {
		fmt.Fprintln(t.err, "No browser opened. If this computer has none, make a key in the panel (Settings, Command line) and use --key.")
	}
	select {
	case a := <-got:
		if a.code == "" {
			return "", exitError{exitSignin, "the panel said no"}
		}
		return swap(s, a.code, verifier)
	case <-time.After(loginWait):
		return "", exitError{exitSignin, "nobody answered in the browser. Run cirrusux login again"}
	}
}

func swap(s server, code, verifier string) (string, error) {
	form := url.Values{"code": {code}, "verifier": {verifier}}
	res, err := newClient(s).send(context.Background(), "POST", "/key", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var v struct{ Key string }
	if err := json.NewDecoder(res.Body).Decode(&v); err != nil || v.Key == "" {
		return "", errors.New("the panel's answer isn't readable")
	}
	return v.Key, nil
}

func openBrowser(page string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", page).Run()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", page).Run()
	}
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return errors.New("no display")
	}
	return exec.Command("xdg-open", page).Start()
}

// logout removes the key, in the panel and here.
func logout(t *tool, args []string) error {
	if len(args) != 0 {
		return usagef("use it as: cirrusux logout [--server NAME]")
	}
	set, err := t.load()
	if err != nil {
		return err
	}
	name := set.Use
	if t.flags.on("server") {
		name = t.flags["server"]
	}
	s, ok := set.Servers[name]
	if !ok {
		return errNoServer
	}
	if s, err = t.withKey(s); err == nil {
		err = newClient(s).call(context.Background(), "DELETE", "/key", nil, nil)
	}
	var e exitError
	if s.Key != "" && errors.As(err, &e) && e.code == exitSignin {
		err = nil // it had ended already
	}
	t.drop(s)
	delete(set.Servers, name)
	if set.Use == name {
		set.Use = ""
		for other := range set.Servers {
			set.Use = other
		}
	}
	if serr := t.save(set); serr != nil {
		return serr
	}
	if err != nil {
		return fmt.Errorf("signed out here, but the key still works until you remove it in the panel (Settings, Command line): %w", err)
	}
	fmt.Fprintf(t.err, "Signed out of %s.\n", name)
	return nil
}
