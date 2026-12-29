package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/githost"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/snapshot"
	"cirrusux/internal/storage"
)

// Phase 2 actions. The gateway never connects to the server: the agent asks for
// work over its own outbound connection (a long poll on /agent/commands),
// runs it, and reports back on /agent/results. the server keeps no listening
// port, and the idle check doesn't count outbound connections.

// ActionReq names one action and its arguments, from a fixed list.
type ActionReq struct {
	Action string            `json:"action"`
	Args   map[string]string `json:"args,omitempty"`
	// secret is a key the owner typed for this one action. It goes to the
	// agent and nowhere else: not in the log, the queue's answers or a file.
	secret string
}

type actionSpec struct {
	label func(args map[string]string) string
	check func(args map[string]string, snap *snapshot.Snapshot) error
	undo  func(args map[string]string) *ActionReq
	// secret checks the key an action takes and tidies it; nil: it takes none.
	secret func(args map[string]string, key string) (string, error)
	// Read-only actions (reports) don't go in the audit log or changelog.
	readOnly bool
	// local actions run on the gateway itself, not on the server (Git
	// hosting). They return their undo, which may need values found while
	// running.
	local        func(s *Server, ctx context.Context, args map[string]string) (undo *ActionReq, out []string, err error)
	localTimeout time.Duration
}

var stayLabels = map[string]string{"30": "for 30 min", "120": "for 2 h", "forever": "until allowed to sleep"}

var actionSpecs = map[string]actionSpec{
	"stay_awake": {
		label: func(a map[string]string) string { return "Kept {server} awake " + stayLabels[a["minutes"]] },
		check: func(a map[string]string, _ *snapshot.Snapshot) error {
			if _, ok := stayLabels[a["minutes"]]; !ok {
				return fmt.Errorf("minutes must be 30, 120 or forever")
			}
			return nil
		},
		undo: func(map[string]string) *ActionReq { return &ActionReq{Action: "allow_sleep"} },
	},
	"allow_sleep": {
		label: func(map[string]string) string { return "Allowed {server} to sleep" },
	},
	"container_start": {
		label: func(a map[string]string) string { return "Started " + a["name"] },
		check: checkContainer,
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "container_stop", Args: map[string]string{"name": a["name"]}}
		},
	},
	"container_stop": {
		label: func(a map[string]string) string { return "Stopped " + a["name"] },
		check: checkContainer,
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "container_start", Args: map[string]string{"name": a["name"]}}
		},
	},
	"container_restart": {
		label: func(a map[string]string) string { return "Restarted " + a["name"] },
		check: checkContainer,
	},
	"backup_run": {
		label: func(map[string]string) string { return "Started a system backup" },
	},
	"av_run": {
		label: func(map[string]string) string { return "Started a virus scan" },
	},
	// The app store (Phase 5b). The gateway checks the app and the shape of
	// the options; the helper checks everything again against the server.
	"app_install": {
		label: func(a map[string]string) string { return "Started installing " + appName(a["app"]) },
		check: checkInstall,
		undo: func(a map[string]string) *ActionReq {
			return &ActionReq{Action: "app_remove", Args: map[string]string{"app": a["app"]}}
		},
	},
	"app_update": {
		label: updateLabel,
		check: func(a map[string]string, snap *snapshot.Snapshot) error {
			if err := checkInstalled(a, snap); err != nil {
				return err
			}
			if !catalogue.ValidPin(a["tag"], a["digest"]) {
				return errBadPin
			}
			if a["data"] != "" && (a["data"] != "before" || a["store"] != "") {
				return errors.New("data is before, and only for going back to the previous version")
			}
			return checkOptions(a)
		},
	},
	"app_configure": {
		label: func(a map[string]string) string { return "Started changing " + appName(a["app"]) + "'s settings" },
		check: checkConfigure,
	},
	"app_own": ownSpec,
	"app_remove": {
		label: func(a map[string]string) string {
			return "Started removing " + appName(a["app"]) + " (its folder is archived)"
		},
		check: checkInstalled,
	},
	// OS updates (Phase 6b): a check reads; an upgrade changes the system
	// and can't be undone, which its confirmation says.
	"os_check": {
		label:    func(map[string]string) string { return "Checked for OS updates" },
		readOnly: true,
	},
	"os_upgrade": {
		label: func(map[string]string) string { return "Started installing OS package updates" },
	},
	// Storage (Phase 6c): measuring reads; deleting from the archive is the
	// only deletion in CirrusUX. It has no undo, and it takes the entry's
	// name twice: once picked, once typed.
	"storage_scan": {
		label:    func(map[string]string) string { return "Measured the storage" },
		readOnly: true,
	},
	"archive_delete": {
		label: func(a map[string]string) string { return "Deleted " + a["name"] + " from the archive" },
		check: checkArchiveDelete,
	},
	// Logs (Phase 6b): one recent window, never followed.
	"logs": {
		label:    func(a map[string]string) string { return "Read logs of " + a["source"] },
		check:    checkLogSource,
		readOnly: true,
	},
	"egress_report": {
		label:    func(map[string]string) string { return "Egress report" },
		readOnly: true,
	},
}

func checkArchiveDelete(a map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || snap.Storage == nil || !slices.ContainsFunc(snap.Storage.Archive, func(e storage.Entry) bool { return e.Name == a["name"] }) {
		return fmt.Errorf("%q isn't in the archive the server last reported", a["name"])
	}
	if a["confirm"] != a["name"] {
		return fmt.Errorf("type the name exactly to confirm")
	}
	return nil
}

// checkLogSource accepts a container the agent reported, or one of
// CirrusUX's own units.
func checkLogSource(a map[string]string, snap *snapshot.Snapshot) error {
	if n, err := strconv.Atoi(a["lines"]); a["lines"] != "" && (err != nil || n < 1 || n > 1000) {
		return fmt.Errorf("lines: 1 to 1000")
	}
	kind, name, _ := strings.Cut(a["source"], ":")
	switch kind {
	case "container":
		return checkContainer(map[string]string{"name": name}, snap)
	case "unit":
		if helperapi.UnitRe.MatchString(name) {
			return nil
		}
	}
	return fmt.Errorf("logs come from a container or a CirrusUX unit (cirrusux-….service)")
}

func checkInstalled(a map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || !slices.ContainsFunc(snap.Apps, func(x snapshot.App) bool { return x.ID == a["app"] }) {
		return fmt.Errorf("%s isn't installed from CirrusStore", appName(a["app"]))
	}
	return nil
}

// checkContainer only accepts containers the agent last reported.
func checkContainer(a map[string]string, snap *snapshot.Snapshot) error {
	if snap == nil || !slices.ContainsFunc(snap.Containers, func(c snapshot.Container) bool { return c.Name == a["name"] }) {
		return fmt.Errorf("unknown container %q", a["name"])
	}
	return nil
}

// Validate checks an action and its arguments, dropping any argument the
// action doesn't use.
func (q ActionReq) Validate(snap *snapshot.Snapshot) (ActionReq, actionSpec, error) {
	spec, ok := actionSpecs[q.Action]
	if !ok {
		return q, spec, fmt.Errorf("unknown action %q", q.Action)
	}
	clean := ActionReq{Action: q.Action}
	// "signed" is never taken from the panel: postAction adds it from the
	// verified cache.
	for _, k := range []string{"minutes", "name", "app", "definition", "store", "options", "tag", "digest", "source", "lines", "confirm",
		"to", "description", "url", "branch", "ref", "sha", "trash", "version", "user", "key", "fingerprint", "role", "servers", "search", "dns", "routes", "on_push", "wake", "on_schedule", "tag_from", "require", "mode", "hours", "tags", "id", "message", "file", "match", "was", "number", "method", "days", "pull", "report", "secrets", "max_file", "blocked", "copy", "links", "region", "bucket", "port", "keep", "package", "base", "data"} {
		if v, ok := q.Args[k]; ok {
			if clean.Args == nil {
				clean.Args = map[string]string{}
			}
			clean.Args[k] = v
		}
	}
	if spec.check != nil {
		if err := spec.check(clean.Args, snap); err != nil {
			return clean, spec, err
		}
	}
	if spec.secret != nil {
		var err error
		if clean.secret, err = spec.secret(clean.Args, q.secret); err != nil {
			return clean, spec, err
		}
	}
	return clean, spec, nil
}

// label is the action's audit text with the server's name filled in.
func (s *Server) label(spec actionSpec, args map[string]string) string {
	return strings.NewReplacer("{server}", s.serverName(), "{gateway}", s.cfg.GatewayName).Replace(spec.label(args))
}

// ---- HTTP ----

func (s *Server) postAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ActionReq
		Secret string `json:"secret"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10)).Decode(&body); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	req := body.ActionReq
	req.secret = body.Secret
	snap := s.store.Snapshot()
	clean, spec, err := req.Validate(snap)
	if err != nil {
		if e := (*githost.Error)(nil); errors.As(err, &e) {
			slog.Info("git refused", "action", req.Action, "code", e.Code, "msg", e.Msg)
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !s.mayAct(accessOf(r), clean) {
		http.Error(w, s.refusal(clean.Action), http.StatusForbidden)
		return
	}
	if !cliMayAct(r, clean.Action, spec) {
		problem(w, http.StatusForbidden, "level", onlyLooks)
		return
	}
	if err := s.checkSelf(clean, snap); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if spec.local != nil {
		s.postLocal(w, r, clean, spec)
		return
	}
	c, code, err := s.enqueue(clean, spec, snap, userOf(r), via(r.Context())+suggested(r))
	if err != nil {
		s.sayAsleep(w, clean.Action, snap)
		http.Error(w, err.Error(), code)
		return
	}
	writeJSONStatus(w, http.StatusAccepted, map[string]string{"id": c.ID})
}

// suggested goes in the log for what a model proposed and the person
// confirmed.
func suggested(r *http.Request) string {
	if r.URL.Query().Get("suggested") == "1" {
		return " (suggested by the assistant)"
	}
	return ""
}

// enqueue hands a checked action to the agent, or says why it can't be
// done now, with the HTTP status for that. note goes after what the log says.
func (s *Server) enqueue(clean ActionReq, spec actionSpec, snap *snapshot.Snapshot, who, note string) (*Command, int, error) {
	if msg := s.agentRefuses(clean.Action, snap); msg != "" {
		return nil, http.StatusConflict, errors.New(msg)
	}
	if v := s.power.View(time.Now(), snap); v.State != "awake" {
		return nil, http.StatusConflict, errors.New(s.serverName() + " isn't awake. Wake it first.")
	}
	if clean.Action == "app_own" {
		return s.enqueueOwn(clean, spec, snap, who, note)
	}
	finishFileArgs(&clean, who)
	c := &Command{ActionReq: clean, Label: s.label(spec, clean.Args) + note, Who: who, ReadOnly: spec.readOnly}
	if spec.undo != nil {
		if u := spec.undo(clean.Args); u != nil && !s.manyOnlyAction(u.Action) {
			c.Undo = u
		}
	}
	if clean.Action == "app_install" {
		if err := s.installApp(clean.Args); err != nil {
			return nil, http.StatusBadRequest, err
		}
	}
	if clean.Action == "app_configure" {
		// Its undo goes back to the choices it runs with now.
		for _, x := range snap.Apps {
			if x.ID == clean.Args["app"] && x.Options != nil {
				if b, err := json.Marshal(x.Options); err == nil {
					c.Undo = &ActionReq{Action: "app_configure", Args: map[string]string{"app": x.ID, "options": string(b)}}
				}
			}
		}
	}
	if clean.Action == "app_update" {
		// Only versions the last check found, a newer signed definition, or
		// back to the previous one.
		if err := s.checkUpdate(clean.Args, snap); err != nil {
			return nil, http.StatusBadRequest, err
		}
		// Its undo goes back to what runs now.
		for _, x := range snap.Apps {
			// A definition update on the same version can't be undone this way.
			if x.ID == clean.Args["app"] && catalogue.ValidPin(x.Tag, x.Digest) && (x.Tag != clean.Args["tag"] || x.Digest != clean.Args["digest"]) {
				c.Undo = &ActionReq{Action: "app_update", Args: map[string]string{"app": x.ID, "tag": x.Tag, "digest": x.Digest}}
				if clean.Args["data"] != "" {
					c.Undo.Args["data"] = clean.Args["data"] // today's data comes back too
				}
			}
		}
	}
	s.queue.Add(c)
	return c, 0, nil
}

func (s *Server) getAction(w http.ResponseWriter, r *http.Request) {
	c, ok := s.queue.Get(r.PathValue("id"))
	if !ok || c.Who != userOf(r) && !accessOf(r).Owner() {
		http.Error(w, "no such action", http.StatusNotFound)
		return
	}
	// A key that only looks doesn't read the answer to what it may not ask.
	if !cliMayAct(r, c.Action, actionSpecs[c.Action]) {
		problem(w, http.StatusForbidden, "level", onlyLooks)
		return
	}
	writeJSON(w, answerFor(accessOf(r), c))
}

// agentCommands is the agent's long poll: one command, or 204 after ~25 s.
func (s *Server) agentCommands(w http.ResponseWriter, r *http.Request) {
	c := s.queue.Next(r.Context())
	if c == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	out := map[string]any{"id": c.ID, "action": c.Action, "args": c.Args}
	if c.secret != "" {
		out["secret"] = c.secret
	}
	writeJSON(w, out)
}

// maxResult is more than an agent sends: it cuts output to 200 KB, which
// JSON can make up to six times longer.
const maxResult = 2 << 20

func (s *Server) agentResults(w http.ResponseWriter, r *http.Request) {
	var res struct {
		ID     string   `json:"id"`
		OK     bool     `json:"ok"`
		Output []string `json:"output"`
		Error  string   `json:"error"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxResult)).Decode(&res); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	c, ok := s.queue.Complete(res.ID, res.OK, res.Output, res.Error)
	if !ok {
		http.Error(w, "unknown or expired command", http.StatusNotFound)
		return
	}
	s.recordCommand(c)
	if c.Action == "container_stop" && res.OK {
		s.notices.stoppedOnPurpose(c.Args["name"])
	}
	s.buildResult(c)
	w.WriteHeader(http.StatusNoContent)
}
