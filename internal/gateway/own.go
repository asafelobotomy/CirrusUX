package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/store"
)

// Images of the owner's own: a definition written in the panel instead of
// signed by a catalogue. The server takes one only when its root said so
// (APPS_OWN=yes), and the helper checks it as strictly as any other: its own
// folder and the media folders, no privileges, an exact version.

var ownSpec = actionSpec{
	label: func(a map[string]string) string {
		if a["tag"] != "" {
			return "Started changing " + appName(a["app"]) + " (an app of your own)"
		}
		return "Started installing " + appName(a["app"]) + " (an app of your own)"
	},
	check: checkOwn,
}

func checkOwn(a map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || snap.AppsHost == nil || !snap.AppsHost.OwnApps {
		return errors.New("the server doesn't take apps of your own: set APPS_OWN=yes in its host.env and run sudo cirrusux-setup apply apps")
	}
	if a["definition"] == "" {
		return errors.New("no definition")
	}
	def, err := catalogue.Parse([]byte(a["definition"]))
	if err != nil {
		return err
	}
	if def.ID != a["app"] {
		return fmt.Errorf("the definition is for %q, not %q", def.ID, a["app"])
	}
	if slices.ContainsFunc(builtInApps, func(b catalogue.App) bool { return b.ID == def.ID }) {
		return fmt.Errorf("CirrusUX has an app with the id %s already: pick another name", def.ID)
	}
	for _, x := range snap.Apps {
		if x.ID == def.ID && x.Source != store.Own {
			return fmt.Errorf("%s is installed from a catalogue: pick another name", x.Name)
		}
	}
	return checkOptions(a)
}

// enqueueOwn sends a checked app_own on as the install or update it is.
func (s *Server) enqueueOwn(q ActionReq, spec actionSpec, snap *snapshot.Snapshot, who, note string) (*Command, int, error) {
	q, err := s.ownAction(q, snap)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	c := &Command{ActionReq: q, Label: s.label(spec, q.Args) + note, Who: who, Undo: ownUndo(q, snap)}
	s.queue.Add(c)
	return c, 0, nil
}

// ownAction turns a checked app_own into the install or the update it is.
func (s *Server) ownAction(q ActionReq, snap *snapshot.Snapshot) (ActionReq, error) {
	def, err := catalogue.Parse([]byte(q.Args["definition"]))
	if err != nil {
		return q, err
	}
	out := ActionReq{Action: "app_install", Args: map[string]string{"app": def.ID, "store": store.Own}}
	if o := q.Args["options"]; o != "" {
		out.Args["options"] = o
	}
	serial := time.Now().Unix()
	for _, x := range snap.Apps {
		if x.ID != def.ID {
			continue
		}
		out.Action, out.Args["tag"], out.Args["digest"] = "app_update", def.Tag, def.Digest
		serial = max(serial, x.Serial+1)
	}
	f, err := store.PackOwn(def, serial)
	if err != nil {
		return q, err
	}
	out.Args["signed"] = encodeSigned(&f)
	if out.Action == "app_install" {
		if err := s.fillArgs(def, out.Args); err != nil {
			return q, err
		}
	}
	knownNames.Store(def.ID, def.Name)
	return out, nil
}

// ownUndo removes a new app again, or puts a changed one back on the
// version it ran, if that is another one.
func ownUndo(q ActionReq, snap *snapshot.Snapshot) *ActionReq {
	if q.Action == "app_install" {
		return &ActionReq{Action: "app_remove", Args: map[string]string{"app": q.Args["app"]}}
	}
	for _, x := range snap.Apps {
		if x.ID == q.Args["app"] && catalogue.ValidPin(x.Tag, x.Digest) && (x.Tag != q.Args["tag"] || x.Digest != q.Args["digest"]) {
			return &ActionReq{Action: "app_update", Args: map[string]string{"app": x.ID, "tag": x.Tag, "digest": x.Digest}}
		}
	}
	return nil
}

// fullImage is an image's whole name, as docker reads a short one: nginx is
// docker.io/library/nginx.
func fullImage(name string) string {
	name = strings.TrimSpace(name)
	first, _, more := strings.Cut(name, "/")
	switch {
	case !more:
		return "docker.io/library/" + name
	case !strings.ContainsAny(first, ".:"):
		return "docker.io/" + name
	}
	return name
}

// pinImage asks an image's registry for the digest its version has now, so
// what runs is exactly what was confirmed. Only when the owner asks.
func (s *Server) pinImage(w http.ResponseWriter, r *http.Request) {
	var body struct{ Image, Tag string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	image := fullImage(body.Image)
	if !catalogue.ValidImage(image) {
		http.Error(w, "write the image as registry/name, such as ghcr.io/owner/app", http.StatusBadRequest)
		return
	}
	if !catalogue.ValidTag(body.Tag) {
		http.Error(w, "write an exact version, not latest", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	d, err := s.registry.Digest(ctx, image, body.Tag)
	if err != nil {
		http.Error(w, fmt.Sprintf("%s:%s: %v", image, body.Tag, err), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]string{"image": image, "tag": body.Tag, "digest": d})
}
