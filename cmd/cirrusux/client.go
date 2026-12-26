package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

// client talks to one server's gateway, at /cli/… (internal/gateway/cli.go).
type client struct {
	server
	http *http.Client
}

// panelURL reads the panel's address: https, or http on this computer.
func panelURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, errors.New("give the panel's address, such as https://homeserver.example.ts.net")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("%q isn't an address", raw)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !onThisComputer(u.Hostname())) {
		return nil, errors.New("the address has to start with https://, so nobody on the way can read the key")
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, nil
}

func onThisComputer(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

func newClient(s server) *client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 3 * time.Minute,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if want := plainHex(s.Fingerprint); want != "" {
		// This one certificate and no other, whoever vouches for it.
		tr.TLSClientConfig.InsecureSkipVerify = true
		tr.TLSClientConfig.VerifyConnection = func(c tls.ConnectionState) error {
			if got := fingerprint(c); got != want {
				return errChanged
			}
			return nil
		}
	}
	return &client{s, &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

var errChanged = errors.New("the server's certificate isn't the one you accepted. If you didn't replace it, someone may be in between. If you did, run cirrusux login again")

func fingerprint(c tls.ConnectionState) string {
	if len(c.PeerCertificates) == 0 {
		return ""
	}
	sum := sha256.Sum256(c.PeerCertificates[0].Raw)
	return hex.EncodeToString(sum[:])
}

// certificate is the one the server shows, once it was found right.
func (c *client) certificate() ([]byte, error) {
	r, err := http.NewRequest("HEAD", c.URL+"/cli/", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(r)
	if err != nil {
		return nil, reachError(err)
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.PeerCertificates) == 0 {
		return nil, errors.New("the server showed no certificate")
	}
	return res.TLS.PeerCertificates[0].Raw, nil
}

// plainHex is a fingerprint without the colons it is shown with.
func plainHex(s string) string { return strings.ToLower(strings.ReplaceAll(s, ":", "")) }

// shownHex is a fingerprint as the panel and browsers show it.
func shownHex(s string) string {
	var out []string
	for s = strings.ToUpper(s); len(s) >= 2; s = s[2:] {
		out = append(out, s[:2])
	}
	return strings.Join(out, ":")
}

// send makes a request and returns the answer if it went well. The caller
// closes its body.
func (c *client) send(ctx context.Context, method, path string, body io.Reader, kind string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method, c.URL+"/cli"+path, body)
	if err != nil {
		return nil, err
	}
	if f, ok := body.(*os.File); ok {
		// Its size, which a file upload to the server needs beforehand.
		if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() {
			if r.ContentLength = fi.Size(); r.ContentLength == 0 {
				r.Body = http.NoBody
			}
		}
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	if kind != "" {
		r.Header.Set("Content-Type", kind)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return nil, reachError(err)
	}
	if res.StatusCode < 300 {
		return res, nil
	}
	defer res.Body.Close()
	return nil, refused(res)
}

// reachError is why the gateway couldn't be asked, without the address
// that net/http puts in front.
func reachError(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	if errors.Is(err, errChanged) {
		return err
	}
	return fmt.Errorf("can't reach the panel: %w", err)
}

func refused(res *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	msg := strings.TrimSpace(string(b))
	why := res.Header.Get("X-Cirrus-Problem")
	if msg == "" || why == "" && strings.Contains(res.Header.Get("Content-Type"), "html") {
		msg = "the panel answered " + res.Status
	}
	switch {
	case res.StatusCode < 400:
		return errors.New("the address leads somewhere else, such as a proxy's login page. docs/CLI.md says what to let through")
	case why == "signin":
		return exitError{exitSignin, msg}
	case why == "asleep":
		return exitError{exitAsleep, msg}
	case res.StatusCode == http.StatusForbidden:
		return exitError{exitRefused, msg}
	}
	return errors.New(msg)
}

// call asks for path and reads the JSON answer into v, unless v is nil.
func (c *client) call(ctx context.Context, method, path string, in, v any) error {
	var body io.Reader
	kind := ""
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, kind = bytes.NewReader(b), "application/json"
	}
	res, err := c.send(ctx, method, path, body, kind)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if v == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		return fmt.Errorf("the panel's answer isn't readable: %w", err)
	}
	return nil
}
