package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cirrusux/internal/snapshot"
)

func fill(s *snapshot.Snapshot, with string) error { return json.Unmarshal([]byte(with), s) }

const appsHost = `"appsHost":{"runtime":"docker","appsDir":"/srv/apps","mediaRoots":["/srv/media"],"places":[{"path":"/srv/apps"},{"path":"/mnt/big/apps"}],"tz":"UTC","uid":1000,"gid":1000,"groups":{"render":105},"sources":[]}`

func quick(t *testing.T) {
	was := lookEvery
	lookEvery = 20 * time.Millisecond
	t.Cleanup(func() { lookEvery = was })
}

func TestStore(t *testing.T) {
	quick(t)
	r := newRig(t)
	r.login()
	jobs := ""
	r.more = func(s *snapshot.Snapshot) {
		if err := fill(s, `{`+appsHost+jobs+`}`); err != nil {
			t.Error(err)
		}
	}
	asked := make(chan map[string]string, 9)
	r.does = func(id, action string, a map[string]string) (string, bool) {
		asked <- a
		end := `"state":"done","step":"Done"`
		if action == "app_remove" {
			end = `"state":"failed","error":"it is in use"`
		}
		jobs = `,"jobs":[{"id":"` + id + `","action":"` + strings.TrimPrefix(action, "app_") + `","app":"` + a["app"] + `",` + end + `}],"apps":[{"id":"kavita","name":"Kavita","tag":"0.8.0","options":{"ports":{"web":5001},"media":{"books":"/srv/media/books"},"tailnet":8443,"local":true}}]`
		r.report()
		return "started", true
	}
	r.report()
	r.want(r.run("", "store"), 0, "jellyfin", "")
	r.want(r.run("", "store", "show", "kavita"), 0, "=/FOLDER", "")
	r.want(r.run("", "store", "show", "nothing"), exitFailed, "", "no app")
	r.want(r.run("", "store", "sources"), 0, "", "None.")
	r.want(r.run("", "store", "install", "kavita", "books=/etc", "-y"), exitFailed, "", "lists the choices")
	r.want(r.run("", "store", "install", "kavita", "nope=1", "-y"), exitUsage, "", "no choice")
	r.want(r.run("", "store", "install", "kavita", "web=x", "-y"), exitUsage, "", "needs a number")
	r.want(r.run("", "store", "install", "kavita", "books=/srv/media/books", "web=5001"), exitUsage, "", "needs --yes")
	r.want(r.run("", "store", "install", "kavita", "books=/srv/media/books", "web=5001", "-y", "--wait"), 0, "", "Finished.")
	if a := <-asked; a["app"] != "kavita" || !strings.Contains(a["options"], `"web":5001`) || !strings.Contains(a["options"], `"books":"/srv/media/books"`) {
		t.Errorf("asked: %v", a)
	}
	r.want(r.run("", "store", "install", "jellyfin", "cache=/mnt/big/apps", "-y", "--wait"), 0, "", "Finished.")
	if a := <-asked; !strings.Contains(a["options"], `"places":{"cache":"/mnt/big/apps"}`) {
		t.Errorf("asked: %v", a)
	}
	r.want(r.run("", "store"), 0, "installed, 0.8.0", "")
	r.want(r.run("", "store", "show", "kavita"), 0, "web=5001", "")
	r.want(r.run("", "store", "install", "kavita", "-y"), exitFailed, "", "installed already")
	r.want(r.run("", "store", "change", "jellyfin", "web=1", "-y"), exitFailed, "", "isn't installed")
	r.want(r.run("", "store", "change", "kavita", "web=5002", "-y", "--wait"), 0, "", "Finished.")
	if a := <-asked; !strings.Contains(a["options"], `"web":5002`) || !strings.Contains(a["options"], `"books":"/srv/media/books"`) {
		t.Errorf("asked: %v", a)
	}
	r.want(r.run("", "store", "show", "kavita"), 0, "tailnet-https=8443", "")
	r.want(r.run("", "store", "change", "kavita", "tailnet-https=no", "-y"), exitUsage, "", "or off")
	r.want(r.run("", "store", "change", "kavita", "web=5003", "-y", "--wait"), 0, "", "Finished.")
	if a := <-asked; !strings.Contains(a["options"], `"tailnet":8443,"local":true`) {
		t.Errorf("another change lost its address: %v", a)
	}
	r.want(r.run("", "store", "change", "kavita", "tailnet-https=off", "server-only=off", "-y", "--wait"), 0, "", "Finished.")
	if a := <-asked; strings.Contains(a["options"], "tailnet") || strings.Contains(a["options"], "local") {
		t.Errorf("asked: %v", a)
	}
	r.want(r.run("", "store", "remove", "kavita", "-y", "--wait"), exitFailed, "", "it failed: it is in use")
	r.want(r.run("", "store", "--wait"), exitUsage, "", "goes with")
	r.want(r.run("", "store", "install"), exitUsage, "", "use it as")
}

func TestUpdates(t *testing.T) {
	quick(t)
	r := newRig(t)
	r.login()
	r.more = func(s *snapshot.Snapshot) {
		if err := fill(s, `{`+appsHost+`,"install":{"managed":true,"current":"v0.15.0","previous":"v0.14.0"},"osUpdates":{"checked":"2026-12-26T12:00:00Z","packages":[{"name":"curl"}]},
			"apps":[{"id":"kavita","name":"Kavita","tag":"0.8.0","digest":"sha256:`+strings.Repeat("a", 64)+`","previousTag":"0.7.0","previousDigest":"sha256:`+strings.Repeat("b", 64)+`","previousData":"2026-12-20T12:00:00Z"}]}`); err != nil {
			t.Error(err)
		}
	}
	asked := make(chan string, 9)
	r.does = func(_, action string, a map[string]string) (string, bool) {
		asked <- action + " " + a["app"] + " " + a["tag"]
		return "started", true
	}
	r.report()
	r.want(r.run("", "updates"), 0, "packages: 1", "")
	r.want(r.run("", "updates"), 0, "v0.15.0", "")
	r.want(r.run("", "updates", "--json"), 0, `"system": 1`, "")
	r.want(r.run("", "updates", "install", "kavita", "-y"), exitFailed, "", "no update is known")
	r.want(r.run("", "updates", "install", "all", "-y"), exitFailed, "", "no app has an update")
	r.want(r.run("", "updates", "install", "cirrusux", "-y"), exitFailed, "", "updates check first")
	r.want(r.run("", "updates", "install", "system"), exitUsage, "", "needs --yes")
	r.want(r.run("", "updates", "install", "system", "-y"), 0, "started", "")
	r.want(r.run("", "updates", "back", "kavita", "-y"), 0, "started", "")
	r.want(r.run("", "updates", "back", "kavita", "--old-data", "-y"), 0, "started", "")
	r.want(r.run("", "updates", "back", "cirrusux", "--old-data", "-y"), exitUsage, "", "--old-data goes with")
	r.want(r.run("", "updates", "back", "cirrusux", "-y"), 0, "started", "")
	for _, want := range []string{"os_upgrade  ", "app_update kavita 0.7.0", "app_update kavita 0.7.0", "self_rollback  "} {
		if got := <-asked; got != want {
			t.Errorf("asked %q, want %q", got, want)
		}
	}
	r.want(r.run("", "updates", "back", "system"), exitUsage, "", "can't be taken back")
	r.want(r.run("", "updates", "back", "nothing"), exitUsage, "", "no installed app")
	r.want(r.run("", "updates", "back", "gateway", "--wait"), exitUsage, "", "not for the gateway")
	r.want(r.run("", "updates", "install"), exitUsage, "", "use it as")
}

// A server ahead of the last release the panel saw isn't offered that one.
func TestNoOlderRelease(t *testing.T) {
	var u allUpdates
	u.Cirrusux.Latest, u.Cirrusux.Server, u.Cirrusux.Gateway = "v0.15.0", "v0.16.0", "v0.14.0"
	if got := u.newFor(ofCirrusux); got != "" {
		t.Errorf("the server is offered %q", got)
	}
	if got := u.newFor(ofGateway); got != "v0.15.0" {
		t.Errorf("the gateway is offered %q", got)
	}
	err := (&tool{}).installUpdate(nil, state{}, u, ofCirrusux, false)
	if err == nil || !strings.Contains(err.Error(), "it has v0.16.0") {
		t.Errorf("install: %v", err)
	}
}
