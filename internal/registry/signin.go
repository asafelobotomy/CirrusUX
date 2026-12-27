package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SignIn is a name and token for a registry. The token goes to the registry
// itself, or to the token service noted when the sign-in was made, and
// nowhere a later answer or a redirect points to.
type SignIn struct {
	User, Token string
	// Service is the token service's address, without its query; "" when
	// the registry takes the name and token itself.
	Service string
}

// ErrRefused: the registry didn't take the sign-in, or it may not read the
// image.
var ErrRefused = errors.New("the registry refused the sign-in")

// ErrNotPublic: without a sign-in, the registry says there is no such image.
// It says the same of a private one.
var ErrNotPublic = errors.New("no such public image")

// careful is a client that follows a redirect only on the same host.
func (c *Client) careful() *http.Client {
	h := http.Client{Timeout: 30 * time.Second}
	if c.HTTP != nil {
		h = *c.HTTP
	}
	h.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
			return errors.New("the registry points to another address")
		}
		return nil
	}
	return &h
}

// status is a refusal, or any other answer that isn't the one wanted. Some
// registries say "not found" for an image one may not read.
func (c *Client) status(what string, resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		if c.SignIn != nil && resp.StatusCode == http.StatusNotFound {
			return errors.New("there is no such image or version, or the server's sign-in may not read it")
		}
		if c.SignIn != nil {
			return fmt.Errorf("%w: %s", ErrRefused, resp.Status)
		}
		return fmt.Errorf("%w: %s", ErrNotPublic, resp.Status)
	}
	return fmt.Errorf("%s: %s", what, resp.Status)
}

// serviceOf is a token service's address without its query.
func serviceOf(realm *url.URL) string { return realm.Scheme + "://" + realm.Host + realm.Path }

// basic asks again with the name and token, of a registry that takes them
// itself.
func (c *Client) basic(ctx context.Context, method, u, accept, challenge string) (*http.Response, string, error) {
	if !strings.HasPrefix(strings.ToLower(challenge), "basic ") {
		return nil, "", errors.New("the registry signs in another way than before: add the sign-in again")
	}
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.SetBasicAuth(c.SignIn.User, c.SignIn.Token)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, "", c.status("registry", resp)
	}
	return resp, "", nil
}

// TryLogin signs in to a registry, and returns its token service for the
// SignIn ("" when it has none).
func (c Client) TryLogin(ctx context.Context, host, user, token string) (service string, err error) {
	if host == "docker.io" {
		host = "registry-1.docker.io"
	}
	u := c.base(host) + "/v2/"
	c.SignIn = nil
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	challenge := resp.Header.Get("WWW-Authenticate")
	if resp.StatusCode != http.StatusUnauthorized || challenge == "" {
		return "", fmt.Errorf("%s doesn't ask for a sign-in (%s)", host, resp.Status)
	}
	c.SignIn = &SignIn{User: user, Token: token}
	if strings.HasPrefix(strings.ToLower(challenge), "basic ") {
		if resp, _, err = c.basic(ctx, http.MethodGet, u, "", challenge); err != nil {
			return "", err
		}
		resp.Body.Close()
		return "", nil
	}
	for _, m := range paramRe.FindAllStringSubmatch(challenge, -1) {
		if m[1] == "realm" {
			if realm, err := url.Parse(m[2]); err == nil {
				c.SignIn.Service = serviceOf(realm)
			}
		}
	}
	if _, err := c.token(ctx, challenge); err != nil {
		return "", err
	}
	return c.SignIn.Service, nil
}
