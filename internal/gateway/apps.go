package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/store"
)

// checkInstall checks the shape of an install; which app it is, and from
// which source, is looked up by postAction (installApp).
func checkInstall(a map[string]string, snap *snapshot.Snapshot) error {
	if !store.ValidName(a["app"]) {
		return fmt.Errorf("no app %q in the catalogue", a["app"])
	}
	if src := a["store"]; src != "" && src != store.BuiltIn && !store.ValidName(src) {
		return fmt.Errorf("no source %q", src)
	}
	if err := checkOptions(a); err != nil {
		return err
	}
	if snap != nil && slices.ContainsFunc(snap.Apps, func(x snapshot.App) bool { return x.ID == a["app"] }) {
		return fmt.Errorf("%s is already installed", appName(a["app"]))
	}
	return nil
}

// checkOptions checks the shape of the owner's choices; what they may be is
// the helper's to say, against the definition the server holds.
func checkOptions(a map[string]string) error {
	if len(a["options"]) > 4096 {
		return fmt.Errorf("options too long")
	}
	if a["options"] != "" {
		if _, err := catalogue.ParseOptions(a["options"]); err != nil {
			return fmt.Errorf("options: %v", err)
		}
	}
	return nil
}

// checkConfigure checks a change of an installed app's settings: all of its
// choices, as an install gives them.
func checkConfigure(a map[string]string, snap *snapshot.Snapshot) error {
	if err := checkInstalled(a, snap); err != nil {
		return err
	}
	if a["options"] == "" {
		return errors.New("no settings to change to")
	}
	return checkOptions(a)
}

// installApp picks the app an install names from the merged catalogue and,
// for a signed one, hands its envelope on for the helper to verify.
func (s *Server) installApp(args map[string]string) error {
	app, ok := s.findStoreApp(args["store"], args["app"])
	if !ok {
		return fmt.Errorf("no app %q in the catalogue", args["app"])
	}
	if app.NeedsVersion != "" {
		return errors.New(catalogue.NeedsMessage(app.NeedsVersion))
	}
	args["store"] = app.Source
	if app.signed != nil {
		args["signed"] = encodeSigned(app.signed)
	}
	return s.fillArgs(app.App, args)
}

// previewApp renders the file an install would write, with the facts the
// server reported: the same code and inputs as the job itself. A problem
// with the options comes back as a message to show, not an HTTP error.
func (s *Server) previewApp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		App     string            `json:"app"`
		Store   string            `json:"store,omitempty"`
		Options catalogue.Options `json:"options"`
		// Definition is an app of the owner's own, not in any catalogue.
		Definition json.RawMessage `json:"definition,omitempty"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	found, ok := s.findStoreApp(body.Store, body.App)
	app := found.App
	if len(body.Definition) > 0 {
		var err error
		if app, err = catalogue.Parse(body.Definition); err != nil {
			writeJSON(w, map[string]any{"error": err.Error()})
			return
		}
		found, ok = StoreApp{App: app}, true
	}
	if !ok {
		http.Error(w, "no such app", http.StatusNotFound)
		return
	}
	if found.NeedsVersion != "" {
		http.Error(w, catalogue.NeedsMessage(found.NeedsVersion), http.StatusConflict)
		return
	}
	snap := s.store.Snapshot()
	if snap == nil || snap.AppsHost == nil {
		http.Error(w, s.serverName()+" hasn't reported its CirrusStore settings yet (the apps module)", http.StatusConflict)
		return
	}
	hi := snap.AppsHost
	installed := slices.ContainsFunc(snap.Apps, func(x snapshot.App) bool { return x.ID == app.ID })
	if !installed {
		body.Options = s.fillOptions(app, body.Options, snap)
	}
	out := map[string]any{"runtime": hi.Runtime, "mediaRoots": hi.MediaRoots}
	p, err := catalogue.Resolve(app, body.Options, hi.Host())
	if err != nil {
		out["error"] = err.Error()
		writeJSON(w, out)
		return
	}
	if hi.Runtime == "podman" {
		out["file"], out["content"] = "/etc/containers/systemd/"+p.QuadletName(), p.Quadlet()
	} else {
		out["file"], out["content"] = hi.AppsDir+"/"+app.ID+"/compose.yml", p.Compose()
	}
	if !installed {
		out["content"] = out["content"].(string) + p.Starting()
	}
	// Ports another container already publishes: the job would refuse them.
	var clash []string
	for _, pm := range p.Ports {
		for _, c := range snap.Containers {
			if slices.Contains(c.Ports, pm.Host) && (c.Name != app.ID || !installed) {
				clash = append(clash, fmt.Sprintf("port %d is already used by %s", pm.Host, c.Name))
			}
		}
	}
	out["warnings"] = clash
	writeJSON(w, out)
}
