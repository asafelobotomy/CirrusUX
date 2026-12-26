package gateway

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
)

// Where new apps keep things: the owner's folder for each kind of media,
// and the disks for apps' data and cache, chosen once. They fill in what an
// install leaves out, whoever asks (the panel, the wizard, the command line
// tool, a connected app). They change nothing on the server and no app that
// is installed; the helper checks every folder of every install itself.

type appDefaults struct {
	mu   sync.Mutex
	path string
	d    catalogue.Defaults
}

func openAppDefaults(dir string) *appDefaults {
	st := &appDefaults{path: filepath.Join(dir, "app-defaults.json")}
	_ = readFileJSON(st.path, &st.d)
	return st
}

func (st *appDefaults) get() catalogue.Defaults {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.d // never changed in place
}

func (st *appDefaults) set(d catalogue.Defaults) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := fsutil.WriteJSON(st.path, d, 0o600); err != nil {
		slog.Error("app defaults: save", "err", err)
		return errors.New("the folders couldn't be saved")
	}
	st.d = d
	return nil
}

// foldersThere are the names known to be in the first media folder, from
// the last measurement: asking the disk itself could wake it.
func foldersThere(snap *snapshot.Snapshot) []string {
	if snap == nil || snap.Storage == nil || snap.AppsHost == nil || len(snap.AppsHost.MediaRoots) == 0 {
		return nil
	}
	var names []string
	for _, r := range snap.Storage.Roots {
		if r.Path == snap.AppsHost.MediaRoots[0] {
			for _, c := range r.Children {
				names = append(names, c.Name)
			}
		}
	}
	return names
}

// fillOptions adds the owner's defaults to an install's choices.
func (s *Server) fillOptions(app catalogue.App, o catalogue.Options, snap *snapshot.Snapshot) catalogue.Options {
	if snap == nil || snap.AppsHost == nil {
		return o
	}
	return s.appDefaults.get().Fill(app, o, snap.AppsHost.Host(), foldersThere(snap))
}

// fillArgs is fillOptions for an action's options, as JSON.
func (s *Server) fillArgs(app catalogue.App, args map[string]string) error {
	var o catalogue.Options
	if args["options"] != "" {
		var err error
		if o, err = catalogue.ParseOptions(args["options"]); err != nil {
			return err
		}
	}
	b, err := json.Marshal(s.fillOptions(app, o, s.store.Snapshot()))
	if err != nil {
		return err
	}
	if string(b) != "{}" {
		args["options"] = string(b)
	}
	return nil
}

type defaultFolder struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Folder string `json:"folder"`
	Set    bool   `json:"set"` // the owner's choice, not a suggestion
}

func (s *Server) appDefaultsRoutes(api routes) {
	api.HandleFunc("GET /api/apps/defaults", s.getAppDefaults)
	api.HandleFunc("PUT /api/apps/defaults", s.putAppDefaults)
}

type defaultsView struct {
	Folders []defaultFolder   `json:"folders"`
	Places  []helperapi.Place `json:"places"`
	Data    string            `json:"data"`
	Cache   string            `json:"cache"`
}

func (s *Server) defaultsView(snap *snapshot.Snapshot) defaultsView {
	d, h, have := s.appDefaults.get(), snap.AppsHost.Host(), foldersThere(snap)
	v := defaultsView{Folders: []defaultFolder{}, Places: snap.AppsHost.Places, Data: d.Data, Cache: d.Cache}
	for _, f := range catalogue.Folders {
		at := d.Folder(f.Key, h, have)
		v.Folders = append(v.Folders, defaultFolder{f.Key, f.Label, at, at != "" && at == d.Folders[f.Key]})
	}
	if v.Places == nil {
		v.Places = []helperapi.Place{}
	}
	// A place root took away since is no choice any more.
	if (catalogue.Defaults{Data: d.Data}).Check(h) != nil || v.Data == "" {
		v.Data = h.AppsDir
	}
	if (catalogue.Defaults{Cache: d.Cache}).Check(h) != nil || v.Cache == "" {
		v.Cache = h.AppsDir
	}
	return v
}

func (s *Server) getAppDefaults(w http.ResponseWriter, _ *http.Request) {
	snap := s.store.Snapshot()
	if snap == nil || snap.AppsHost == nil {
		http.Error(w, s.serverName()+" hasn't reported its CirrusStore settings yet (the apps module)", http.StatusConflict)
		return
	}
	writeJSON(w, s.defaultsView(snap))
}

func (s *Server) putAppDefaults(w http.ResponseWriter, r *http.Request) {
	var d catalogue.Defaults
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	snap := s.store.Snapshot()
	if snap == nil || snap.AppsHost == nil {
		http.Error(w, s.serverName()+" hasn't reported its CirrusStore settings yet (the apps module)", http.StatusConflict)
		return
	}
	for k, f := range d.Folders {
		if f == "" {
			delete(d.Folders, k) // back to the suggestion
		}
	}
	if err := d.Check(snap.AppsHost.Host()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.appDefaults.set(d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.record(AuditEntry{Who: userOf(r), What: "Changed where new apps keep their files" + via(r.Context())})
	writeJSON(w, s.defaultsView(snap))
}
