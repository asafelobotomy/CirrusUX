package appjob

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"cirrusux/internal/catalogue"
)

// linkEnv is testEnv with a Sonarr and a qBittorrent. Sonarr's own API is a
// small stand-in that holds its download clients; qBittorrent's isn't asked.
func linkEnv(t *testing.T) (e *Env, clients *[]map[string]any, sonarr, qb Request) {
	e, _, media := testEnv(t)
	clients = &[]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/schema"):
			fmt.Fprint(w, `[{"implementation":"QBittorrent","fields":[{"name":"host"},{"name":"port"},{"name":"apiKey"}]}]`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/downloadclient"):
			m := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&m)
			m["id"] = 1
			*clients = append(*clients, m)
		case r.Method == "DELETE":
			*clients = nil
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/downloadclient"):
			_ = json.NewEncoder(w).Encode(append([]map[string]any{}, *clients...))
		case r.Method == "GET":
			fmt.Fprint(w, `[]`)
		}
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	app := func(id, name string, port int, file, line string) catalogue.App {
		return catalogue.App{ID: id, Name: name, Image: "docker.io/x/" + id, Tag: "1", Digest: "sha256:" + strings.Repeat("a", 64), Network: "media",
			Ports:   []catalogue.Port{{Name: "web", Container: port, Host: port, Main: true}},
			Volumes: []catalogue.Volume{{Name: "config", Path: "/config", Kind: catalogue.KindConfig}, {Name: "data", Path: "/data", Kind: catalogue.KindMedia, Writable: true, Label: "Data"}},
			Files:   []catalogue.File{{Volume: "config", Path: file, Lines: []string{line}}}}
	}
	e.Catalogue = append(e.Catalogue,
		app("sonarr", "Sonarr", 8989, "config.xml", "<Config><ApiKey>{{random:32}}</ApiKey></Config>"),
		app("qbittorrent", "qBittorrent", 8090, "qBittorrent/qBittorrent.conf", "[WebUI]"))
	q := &e.Catalogue[len(e.Catalogue)-1].Files[0]
	q.Lines = append(q.Lines, "APIKey=qbt_{{random:28}}")
	e.Links = Links{File: filepath.Join(filepath.Dir(e.RecordsDir), "links.json"), HTTP: srv.Client(), Pause: time.Millisecond}
	data := map[string]string{"data": media}
	sonarr = Request{Job: "aaaa0001", Action: "install", App: "sonarr", Options: catalogue.Options{Media: data, Ports: map[string]int{"web": port}}}
	qb = Request{Job: "aaaa0002", Action: "install", App: "qbittorrent", Options: catalogue.Options{Media: data}}
	return e, clients, sonarr, qb
}

func TestLinksInEitherOrder(t *testing.T) {
	for _, first := range []string{"sonarr", "qbittorrent"} {
		e, clients, sonarr, qb := linkEnv(t)
		order := []Request{sonarr, qb}
		if first != "sonarr" {
			order = []Request{qb, sonarr}
		}
		for _, r := range order {
			if err := e.Run(context.Background(), r); err != nil {
				t.Fatal(err)
			}
		}
		last := status(t, e, order[1].Job)
		name, _ := e.find(order[0].App)
		if len(*clients) != 1 || last.Detail != "Linked with "+name.Name || status(t, e, order[0].Job).Detail != "" {
			t.Fatalf("%s first: %v %q", first, *clients, last.Detail)
		}
		conf := text(filepath.Join(e.Host.AppsDir, "qbittorrent", "config", "qBittorrent", "qBittorrent.conf"))
		if b, _ := json.Marshal(*clients); !strings.Contains(conf, "APIKey=qbt_") || !strings.Contains(string(b), strings.TrimSpace(conf[strings.Index(conf, "qbt_"):])) {
			t.Errorf("another key: %s in %s", b, conf)
		}
		if strings.Contains(text(e.Links.File), "qbt_") {
			t.Error("a key was kept")
		}

		// Taken away by the owner: a change of settings leaves it so.
		*clients = nil
		r := qb
		r.Job, r.Action, r.Options.Ports = "aaaa0003", "configure", map[string]int{"web": 8091}
		if err := e.Run(context.Background(), r); err != nil || len(*clients) != 0 {
			t.Errorf("made again: %v %v", *clients, err)
		}
		// Installed anew, it is linked anew; removed, its link goes.
		for i, want := range []int{0, 1, 0} {
			r := Request{Job: fmt.Sprintf("aaaa001%d", i), Action: "remove", App: "qbittorrent"}
			if i == 1 {
				r.Action, r.Options = "install", qb.Options
			}
			now := e.Now().Add(time.Hour)
			e.Now = func() time.Time { return now }
			if err := e.Run(context.Background(), r); err != nil || len(*clients) != want {
				t.Errorf("step %d: %v %v", i, *clients, err)
			}
		}
	}
}

// A link that fails never fails the install, and the next job tries again.
func TestLinkFailureIsSaid(t *testing.T) {
	e, clients, sonarr, qb := linkEnv(t)
	if err := e.Run(context.Background(), sonarr); err != nil {
		t.Fatal(err)
	}
	client := e.Links.HTTP
	e.Links.HTTP = &http.Client{Transport: &http.Transport{DialContext: nil, Proxy: func(*http.Request) (*url.URL, error) { return nil, fmt.Errorf("down") }}}
	if err := e.Run(context.Background(), qb); err != nil {
		t.Fatal(err)
	}
	if s := status(t, e, qb.Job); s.State != "done" || s.Detail != "Not linked with Sonarr: Sonarr didn't answer: down" {
		t.Errorf("%+v", s)
	}
	e.Links.HTTP = client
	qb.Job, qb.Action, qb.Options.Ports = "aaaa0003", "configure", map[string]int{"web": 8091}
	if err := e.Run(context.Background(), qb); err != nil || len(*clients) != 1 {
		t.Errorf("not tried again: %v %v", *clients, err)
	}
}

// An app of another source may be called sonarr; it gets nobody's key.
func TestOnlyOwnCatalogueIsLinked(t *testing.T) {
	e, clients, sonarr, qb := linkEnv(t)
	if err := e.Run(context.Background(), sonarr); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(e.RecordsDir, "sonarr.json")
	put(t, file, strings.Replace(text(file), `"app"`, `"source":"someone","app"`, 1))
	if rec, _ := e.record("sonarr"); rec.Source != "someone" {
		t.Fatal(rec.Source)
	}
	if err := e.Run(context.Background(), qb); err != nil || len(*clients) != 0 || status(t, e, qb.Job).Detail != "" {
		t.Errorf("%v %v", *clients, err)
	}
}

func TestReadInside(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	put(t, filepath.Join(outside, "key"), "theirs")
	os.Symlink(filepath.Join(outside, "key"), filepath.Join(dir, "link"))
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Skip(err)
	}
	put(t, filepath.Join(dir, "file"), "mine")
	for name, want := range map[string]string{"link": "", "pipe": "", "gone": "", "file": "mine"} {
		b, err := readInside(dir, name)
		if string(b) != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q %v", name, b, err)
		}
	}
	if err := replaceInside(dir, "link", []byte("x")); err == nil {
		t.Error("replaced a link")
	}
	if err := replaceInside(dir, "file", []byte("new")); err != nil || text(filepath.Join(dir, "file")) != "new" || text(filepath.Join(outside, "key")) != "theirs" {
		t.Error(err)
	}
}

func TestLibraryFolder(t *testing.T) {
	for _, c := range []struct{ have, want string }{
		{"", "series"}, {"downloads music Films .Trash-1000", "series"}, {"downloads TV", "TV"},
		{"tv series", ""}, {"Serien", ""},
	} {
		dir := t.TempDir()
		for _, n := range strings.Fields(c.have) {
			os.Mkdir(filepath.Join(dir, n), 0o755)
		}
		if got, err := libraryFolder(dir, libraryNames["sonarr"]); err != nil || got != c.want {
			t.Errorf("%q: %q %v", c.have, got, err)
		}
	}
}
