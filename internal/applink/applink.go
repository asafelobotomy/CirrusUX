// Package applink connects the download apps to each other through their own
// APIs, as their owner would in their settings: Sonarr, Radarr and Lidarr to
// qBittorrent and SABnzbd, Prowlarr and Bazarr to Sonarr and the others, and
// Seerr to Sonarr and Radarr. Everything it sends or reads is between root
// and apps on this server; which apps those are is internal/appjob's to say.
package applink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// App is one side of a link.
type App struct {
	ID, Name string
	URL      string // where the server itself reaches it
	Port     int    // where the other apps do, under its id
	Key      string // its API key
}

// inside is the app's address for the other apps.
func (a App) inside() string { return fmt.Sprintf("http://%s:%d", a.ID, a.Port) }

// targets says which apps each app is linked to. The link is a setting of
// the first one, its owner.
var targets = map[string][]string{
	"sonarr":   {"qbittorrent", "sabnzbd"},
	"radarr":   {"qbittorrent", "sabnzbd"},
	"lidarr":   {"qbittorrent", "sabnzbd"},
	"prowlarr": {"sonarr", "radarr", "lidarr"},
	"bazarr":   {"sonarr", "radarr"},
	"seerr":    {"sonarr", "radarr"},
}

// owners in the order their links are made.
var owners = []string{"sonarr", "radarr", "lidarr", "prowlarr", "bazarr", "seerr"}

// Pair is a link: a setting of Owner that points to Target.
type Pair struct{ Owner, Target string }

func (p Pair) String() string { return p.Owner + ":" + p.Target }

// Pairs are the links id has a side in, in the order to make them.
func Pairs(id string) []Pair {
	var out []Pair
	for _, o := range owners {
		for _, t := range targets[o] {
			if id == o || id == t {
				out = append(out, Pair{o, t})
			}
		}
	}
	return out
}

// Client talks to the apps.
type Client struct{ HTTP *http.Client }

// Make makes the link from owner to target, or gives the one that is there
// target's address and key again. What else the owner set on it stays. One
// that was made before and isn't there any more (again) was taken away by
// the owner, and stays away. Seerr has no API for it before its first
// sign-in: SeerrSettings.
func (c Client) Make(ctx context.Context, owner, target App, again bool) error {
	switch owner.ID {
	case "sonarr", "radarr", "lidarr":
		return c.downloadClient(ctx, owner, target, again)
	case "prowlarr":
		return c.application(ctx, owner, target, again)
	case "bazarr":
		return c.bazarr(ctx, owner, target, again)
	}
	return fmt.Errorf("%s has no links", owner.Name)
}

// Undo takes the link away again, when target is removed.
func (c Client) Undo(ctx context.Context, owner, target App) error {
	switch owner.ID {
	case "sonarr", "radarr", "lidarr":
		return c.drop(ctx, owner, arrAPI[owner.ID]+"/downloadclient", func(r resource) bool { return r.field("host") == target.ID })
	case "prowlarr":
		return c.drop(ctx, owner, "/api/v1/applications", func(r resource) bool { return hostIs(r.field("baseUrl"), target.ID) })
	case "bazarr":
		have, err := c.bazarrHas(ctx, owner, target)
		if err != nil || !have.ours(target) {
			return err
		}
		return c.bazarrSet(ctx, owner, url.Values{"settings-general-use_" + target.ID: {"false"}})
	}
	return fmt.Errorf("%s has no links", owner.Name)
}

// DropIndexers takes the indexers Prowlarr gave an app away again, when
// Prowlarr is removed.
func (c Client) DropIndexers(ctx context.Context, arr App) error {
	return c.drop(ctx, arr, arrAPI[arr.ID]+"/indexer", func(r resource) bool { return hostIs(r.field("baseUrl"), "prowlarr") })
}

func hostIs(v any, host string) bool {
	s, _ := v.(string)
	u, err := url.Parse(s)
	return err == nil && u.Hostname() == host
}

// maxAnswer is more than any of these apps' answers.
const maxAnswer = 8 << 20

// do sends one request and reads its answer into out. An error never holds
// what was sent: that may be a key.
func (c Client) do(ctx context.Context, a App, method, path string, in, out any) error {
	var body io.Reader
	kind := ""
	switch v := in.(type) {
	case nil:
	case url.Values:
		body, kind = strings.NewReader(v.Encode()), "application/x-www-form-urlencoded"
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		body, kind = bytes.NewReader(b), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, a.URL+path, body)
	if err != nil {
		return fmt.Errorf("%s has no usable address", a.Name)
	}
	req.Header.Set("X-Api-Key", a.Key)
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		if u := (*url.Error)(nil); errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("%s didn't answer: %w", a.Name, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%s stopped answering: %w", a.Name, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s answered %d%s", a.Name, resp.StatusCode, reason(b))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s gave an answer CirrusUX can't read", a.Name)
	}
	return nil
}

// reason is what an app in the Sonarr family says is wrong with a setting.
func reason(b []byte) string {
	var said []struct {
		Message string `json:"errorMessage"`
	}
	if json.Unmarshal(b, &said) != nil || len(said) == 0 || said[0].Message == "" {
		return ""
	}
	m := []rune(said[0].Message)
	return ": " + string(m[:min(len(m), 200)])
}

// resource is a download client, an application or an indexer: settings of
// its own, and a list of fields. It goes back as it came, but for what
// CirrusUX sets.
type resource map[string]any

func (r resource) fields() []any { f, _ := r["fields"].([]any); return f }

func (r resource) field(name string) any {
	for _, f := range r.fields() {
		if m, ok := f.(map[string]any); ok && m["name"] == name {
			return m["value"]
		}
	}
	return nil
}

func (r resource) set(values map[string]any) {
	for _, f := range r.fields() {
		if m, ok := f.(map[string]any); ok {
			if v, ok := values[fmt.Sprint(m["name"])]; ok {
				m["value"] = v
			}
		}
	}
}

func (r resource) id() string { n, _ := r["id"].(float64); return fmt.Sprint(int64(n)) }

// put makes or refreshes a resource at path: the one mine finds, else a new
// one of this implementation, with first as its other values.
func (c Client) put(ctx context.Context, a App, path, implementation, name string, mine func(resource) bool, values, first map[string]any, again bool) error {
	var have []resource
	if err := c.do(ctx, a, http.MethodGet, path, nil, &have); err != nil {
		return err
	}
	if i := slices.IndexFunc(have, func(r resource) bool { return r["implementation"] == implementation && mine(r) }); i >= 0 {
		have[i].set(values)
		// Its owner may have turned it off, or given it a setting the test
		// doesn't like: that is theirs.
		return c.do(ctx, a, http.MethodPut, path+"/"+have[i].id()+"?forceSave=true", have[i], nil)
	}
	if again {
		return nil
	}
	var kinds []resource
	if err := c.do(ctx, a, http.MethodGet, path+"/schema", nil, &kinds); err != nil {
		return err
	}
	i := slices.IndexFunc(kinds, func(r resource) bool { return r["implementation"] == implementation })
	if i < 0 {
		return fmt.Errorf("this version of %s doesn't know %s", a.Name, name)
	}
	r := kinds[i]
	r["name"], r["enable"] = name, true
	delete(r, "presets")
	r.set(values)
	r.set(first)
	return c.do(ctx, a, http.MethodPost, path, r, nil) // a.Name tries it first
}

func (c Client) drop(ctx context.Context, a App, path string, mine func(resource) bool) error {
	var have []resource
	if err := c.do(ctx, a, http.MethodGet, path, nil, &have); err != nil {
		return err
	}
	for _, r := range have {
		if mine(r) {
			if err := c.do(ctx, a, http.MethodDelete, path+"/"+r.id(), nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
