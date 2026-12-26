package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// raw is a request of the agent's with a file in it.
func (r *rig) raw(method, path, body string, form bool) string {
	var send io.Reader
	if method == "POST" {
		send = strings.NewReader(body)
	}
	q, _ := http.NewRequestWithContext(r.t.Context(), method, r.URL+path, send)
	q.Header.Set("Authorization", "Bearer "+agentToken)
	if form {
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := r.Client().Do(q)
	if err != nil {
		r.t.Error(err)
		return ""
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestFiles(t *testing.T) {
	r := newRig(t)
	r.login()
	var mu sync.Mutex
	has := map[string]string{"/srv/media/a.txt": "one"}
	asked := map[string]string{}
	r.more = func(s *snapshot.Snapshot) { s.Features = []string{helperapi.ModFiles} }
	r.does = func(id, action string, args map[string]string) (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		asked[action] = args["file"] + " " + args["to"]
		switch action {
		case "files_places":
			return `{"drives":[{"path":"/srv/media","label":"Media","diskSize":4000000000000,"diskFree":1000000000000}],"deleted":[{"id":"20261226-120000-0a0b0c0d","path":"/srv/media/old","size":5,"at":"2026-12-26T12:00:00Z"}]}`, true
		case "files_list":
			if args["file"] != "/srv/media" {
				return "not a folder", true
			}
			return `{"path":"/srv/media","entries":[{"name":"Films","type":"folder","mode":"755","owner":"owner"},{"name":"a\u001b[2J.txt","type":"file","size":3,"mode":"644","owner":"owner"}],"total":2}`, true
		case "files_get":
			go func() {
				r.raw("POST", "/agent/files/"+id, has[args["file"]], false)
				r.raw("POST", "/agent/files/"+id+"/done", "error=", true)
			}()
			return "started", true
		case "files_put":
			go func() {
				got := r.raw("GET", "/agent/files/"+id, "", false)
				said := ""
				mu.Lock()
				if _, taken := has[args["file"]]; taken {
					said = "there is one already"
				} else {
					has[args["file"]] = got
				}
				mu.Unlock()
				r.raw("POST", "/agent/files/"+id+"/done", url.Values{"error": {said}}.Encode(), true)
			}()
			return "started", true
		}
		return "", false
	}
	r.report()
	r.want(r.run("", "files"), 0, "1.0 TB of 4.0 TB", "")
	got := r.run("", "files", "/srv/media/")
	r.want(got, 0, "Films/", "")
	if strings.Contains(got.out, "\x1b") {
		t.Errorf("an escape reached the terminal: %q", got.out)
	}
	r.want(r.run("", "files", "/srv/media", "--json"), 0, `"total": 2`, "")

	here := t.TempDir()
	t.Chdir(here)
	r.want(r.run("", "files", "get", "/srv/media/a.txt"), 0, "", "Saved a.txt")
	r.want(r.run("", "files", "get", "/srv/media/a.txt"), exitFailed, "", "exists")
	r.want(r.run("", "files", "get", "/srv/media/a.txt", "--output", "-"), 0, "one", "")

	for name, text := range map[string]string{"b.txt": "two", "empty": ""} {
		if err := os.WriteFile(filepath.Join(here, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r.want(r.run("", "files", "put", "b.txt", "/srv/media"), exitUsage, "", "needs --yes")
	r.want(r.run("", "files", "put", "b.txt", "empty", "/srv/media", "-y"), 0, "", "Uploaded /srv/media/empty")
	r.want(r.run("", "files", "put", "b.txt", "/srv/media/c.txt", "-y"), 0, "", "Uploaded /srv/media/c.txt")
	r.want(r.run("", "files", "put", "b.txt", "/srv/media/", "-y"), exitFailed, "", "There is one already")
	mu.Lock()
	if e, ok := has["/srv/media/empty"]; has["/srv/media/b.txt"] != "two" || has["/srv/media/c.txt"] != "two" || !ok || e != "" {
		t.Errorf("uploaded: %q", has)
	}
	mu.Unlock()
	r.want(r.run("", "files", "put", here, "/srv/media", "-y"), exitUsage, "", "isn't a file")

	r.want(r.run("", "files", "folder", "/srv/media/New", "-y"), 0, "", "")
	r.want(r.run("", "files", "move", "/srv/media/New", "/srv/media/Old", "-y"), 0, "", "To undo it: cirrusux do files_move file=/srv/media/Old to=/srv/media/New")
	r.want(r.run("", "files", "delete", "/srv/media/Old", "-y"), 0, "", "To undo it: cirrusux do files_restore")
	r.want(r.run("", "files", "deleted"), 0, "/srv/media/old", "")
	r.want(r.run("", "files", "restore", "20261226-120000-0a0b0c0d", "-y"), 0, "", "Put back /srv/media/old")
	r.want(r.run("", "files", "restore", "nothing", "-y"), exitUsage, "", "no deleted file")
	mu.Lock()
	if asked["files_move"] != "/srv/media/New /srv/media/Old" || asked["files_restore"] != "/srv/media/old " {
		t.Errorf("asked: %q", asked)
	}
	mu.Unlock()
	for _, bad := range [][]string{{"nothing"}, {"get", "a.txt"}, {"put", "/srv/x"}, {"/a", "/b"}, {"folder"}} {
		r.want(r.run("", append([]string{"files"}, bad...)...), exitUsage, "", "use it as")
	}
	r.want(r.run("", "files", "--output", "x"), exitUsage, "", "goes with")
	r.want(r.run("", "activity"), 0, "Uploaded /srv/media/c.txt (from the command line, laptop)", "")
}

func TestNetwork(t *testing.T) {
	r := newRig(t)
	r.login()
	asked := make(chan string, 9)
	r.more = func(s *snapshot.Snapshot) {
		if err := fill(s, `{"network":{"hostname":"atlas","interfaces":[{"name":"eno1","kind":"ethernet","state":"up","mbps":1000,"addrs":["192.0.2.10/24"]}],"gateway":"192.0.2.1","dns":["192.0.2.53"]},
			"netEdit":{"resolved":true,"dns":[],"search":[],"tailscale":{"acceptDns":true,"acceptRoutes":false}}}`); err != nil {
			t.Fatal(err)
		}
	}
	r.does = func(_, action string, a map[string]string) (string, bool) {
		asked <- fmt.Sprint(action, " ", a["servers"], " ", a["search"], " ", a["dns"], " ", a["routes"])
		return "ok", true
	}
	r.report()
	r.want(r.run("", "network"), 0, "192.0.2.10/24", "")
	r.want(r.run("", "network"), 0, "Tailscale: dns=on routes=off", "")
	r.want(r.run("", "network", "dns", "192.0.2.53", "192.0.2.54", "--search", "example.com", "-y"), 0, "", "cirrusux network keep")
	r.want(r.run("", "network", "dns", "off", "-y"), 0, "", "")
	r.want(r.run("", "network", "tailscale", "routes=on", "-y"), 0, "", "two minutes")
	for _, want := range []string{"net_dns_set 192.0.2.53,192.0.2.54 example.com  ", "net_dns_set - -  ", "net_tailscale_set   yes yes"} {
		if got := <-asked; got != want {
			t.Errorf("asked %q, want %q", got, want)
		}
	}
	r.want(r.run("", "network", "tailscale", "routes=maybe", "-y"), exitUsage, "", "on or off")
	r.want(r.run("", "network", "tailscale", "x=on", "-y"), exitUsage, "", "should be")
	r.want(r.run("", "network", "dns", "nonsense", "-y"), exitFailed, "", "isn't an IP address")
	r.want(r.run("", "network", "keep", "-y"), exitFailed, "", "no network change")
	r.want(r.run("", "network", "keep", "--search", "x"), exitUsage, "", "goes with")
}
