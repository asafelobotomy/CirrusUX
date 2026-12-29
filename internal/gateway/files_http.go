package gateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/files"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/helperapi"
	"cirrusux/internal/people"
)

// The file manager's uploads and downloads, and what has moved.

// PanelTransfer is one file that went through the file manager.
type PanelTransfer struct {
	At       time.Time `json:"at"`
	Who      string    `json:"who"`
	Received bool      `json:"received"` // the server received it
	Path     string    `json:"path"`
	Bytes    int64     `json:"bytes"`
	Via      string    `json:"via"`
	Failed   bool      `json:"failed,omitempty"`
	// Stopped: it was stopped from the browser, which is no failure of the
	// server's. Failed is set too, for whoever counts what got through.
	Stopped bool   `json:"stopped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// stoppedMsg is the result of a transfer the browser ended: its Stop
// button, a closed page, or a lost connection, which look alike from here.
const stoppedMsg = "Stopped before it finished"

// ended is how a transfer that didn't get through is written in Activity.
func (t PanelTransfer) ended() string {
	if t.Stopped {
		return " (stopped)"
	}
	return " (failed)"
}

// moving is one transfer in progress. The browser's request and the
// agent's meet here.
type moving struct {
	// upload: the browser's body, taken once by the agent. download: the
	// agent's body, once it calls.
	upload   io.Reader
	size     int64
	stream   bool              // the agent doesn't know how long its answer is
	args     map[string]string // more for the agent, such as which part
	download chan incoming
	taken    bool
	result   chan string // the agent's last word: "" or what went wrong
}

type incoming struct {
	body io.Reader
	size int64
	// whole is the whole file's size, if this is a part of one.
	whole int64
	done  chan struct{} // closed when the browser has all of it
}

type fileStore struct {
	path string
	mu   sync.Mutex
	now  map[string]*moving
	past []PanelTransfer
	seen map[string]time.Time // what was looked at lately (files_view.go)
}

const (
	keepTransfers = 500
	maxUpload     = 64 << 30
	// agentWait is how long the server gets to answer for a transfer.
	agentWait = 45 * time.Second
)

func openFiles(p string) *fileStore {
	f := &fileStore{path: p, now: map[string]*moving{}, seen: map[string]time.Time{}}
	_ = readFileJSON(p, &f.past)
	return f
}

func (f *fileStore) remember(t PanelTransfer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.past = append(f.past, t)
	if n := len(f.past) - keepTransfers; n > 0 {
		f.past = slices.Clone(f.past[n:])
	}
	if err := fsutil.WriteJSON(f.path, f.past, 0o600); err != nil {
		slog.Warn("file transfers", "err", err)
	}
}

func (s *Server) fileRoutes(mux *http.ServeMux, api routes) {
	api.HandleFunc("GET /api/files/transfers", s.fileTransfers)
	api.HandleFunc("GET /api/files/download", s.fileDownload)
	api.HandleFunc("PUT /api/files/upload", s.fileUpload)
	api.HandleFunc("POST /api/files/copy", s.fileCopy)
	api.HandleFunc("GET /api/files/view", s.fileView)
	api.HandleFunc("GET /api/files/thumb", s.fileThumb)
	api.HandleFunc("GET /api/files/sizes", s.fileSizes)
	mux.HandleFunc("GET /agent/files/{id}", s.agentOnly(s.agentFileGet))
	mux.HandleFunc("POST /agent/files/{id}", s.agentOnly(s.agentFilePost))
	mux.HandleFunc("POST /agent/files/{id}/done", s.agentOnly(s.agentFileDone))
}

func (s *Server) fileTransfers(w http.ResponseWriter, r *http.Request) {
	s.files.mu.Lock()
	list := slices.Clone(s.files.past)
	s.files.mu.Unlock()
	slices.Reverse(list)
	a := accessOf(r)
	list = slices.DeleteFunc(list, func(t PanelTransfer) bool {
		return !a.At(people.Files, people.All) && t.Who != a.ID && !a.MayRead(t.Path)
	})
	if list == nil {
		list = []PanelTransfer{}
	}
	writeJSON(w, list)
}

// startTransfer checks a transfer and sends the server its command.
func (s *Server) startTransfer(w http.ResponseWriter, r *http.Request, action string, m *moving) (id, p string, ok bool) {
	p = r.URL.Query().Get("path")
	snap := s.store.Snapshot()
	refuse := func(code int, msg string) (string, string, bool) {
		http.Error(w, msg, code)
		return "", p, false
	}
	switch {
	case snap == nil || !slices.Contains(snap.Features, helperapi.ModFiles):
		return refuse(http.StatusConflict, "The file manager isn't switched on for "+s.serverName()+" (docs/FILES.md)")
	case files.CleanPath(p) != nil:
		return refuse(http.StatusBadRequest, "That isn't a full path")
	}
	if msg := s.agentRefuses(action, snap); msg != "" {
		return refuse(http.StatusConflict, msg)
	}
	if v := s.power.View(time.Now(), snap); v.State != "awake" {
		return refuse(http.StatusConflict, s.serverName()+" isn't awake. Wake it first.")
	}
	m.result, m.download = make(chan string, 1), make(chan incoming)
	args := map[string]string{"file": p, "size": strconv.FormatInt(m.size, 10), "by": userOf(r)}
	maps.Copy(args, m.args)
	c := &Command{ActionReq: ActionReq{Action: action, Args: args},
		Label: action, Who: userOf(r), ReadOnly: true}
	// Known before the agent can hear of it.
	s.files.mu.Lock()
	s.queue.Add(c)
	id = c.ID
	s.files.now[id] = m
	s.files.mu.Unlock()
	return id, p, true
}

func (f *fileStore) drop(id string) {
	f.mu.Lock()
	delete(f.now, id)
	f.mu.Unlock()
}

func (f *fileStore) get(id string) *moving {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now[id]
}

// take gives the agent a transfer, once.
func (f *fileStore) take(id string, upload bool) *moving {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.now[id]
	if m == nil || m.taken || (m.upload != nil) != upload {
		return nil
	}
	m.taken = true
	return m
}

// arrival waits for the agent to bring what was asked for. It returns
// nothing at all if the browser went away.
func (s *Server) arrival(r *http.Request, m *moving) (in incoming, code int, msg string) {
	select {
	case <-r.Context().Done():
	case msg := <-m.result:
		return in, http.StatusConflict, sentence(cmp.Or(msg, "the server sent nothing"))
	case <-time.After(agentWait):
		return in, http.StatusGatewayTimeout, s.serverName() + " didn't answer"
	case in = <-m.download:
	}
	return in, 0, ""
}

func (s *Server) fileDownload(w http.ResponseWriter, r *http.Request) {
	m := &moving{}
	id, p, ok := s.startTransfer(w, r, "files_get", m)
	if !ok {
		return
	}
	defer s.files.drop(id)
	t := PanelTransfer{At: time.Now(), Who: userOf(r), Path: p, Via: "Panel"}
	fail := func(code int, msg string) {
		t.Failed, t.Error = true, msg
		s.files.remember(t)
		http.Error(w, msg, code)
	}
	switch in, code, msg := s.arrival(r, m); {
	case code != 0:
		fail(code, msg)
	case in.body != nil:
		defer close(in.done)
		w.Header().Set("Content-Length", strconv.FormatInt(in.size, 10))
		w.Header().Set("Cache-Control", "no-store")
		d := &download{w: w, name: path.Base(p)}
		d.start()
		w.Header().Set("Content-Disposition", attachment(d.name))
		n, err := io.Copy(d, in.body)
		if err == nil && n != in.size {
			err = errors.New("it stopped before all of it arrived")
		}
		t.Bytes = n
		if err != nil {
			t.Failed, t.Error = true, "It stopped before all of it arrived"
			if r.Context().Err() != nil {
				t.Stopped, t.Error = true, stoppedMsg
			}
		}
		s.files.remember(t)
		what := "Downloaded " + p
		if t.Failed {
			what += t.ended()
		}
		s.record(AuditEntry{Who: t.Who, What: what, Area: people.Files, Result: t.Error})
		if err != nil {
			panic(http.ErrAbortHandler) // so the browser knows the file is cut short
		}
	}
}

func (s *Server) fileUpload(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength < 0 || r.ContentLength > maxUpload {
		http.Error(w, "An upload needs a size, up to 64 GB", http.StatusLengthRequired)
		return
	}
	m := &moving{upload: http.MaxBytesReader(w, r.Body, r.ContentLength), size: r.ContentLength}
	id, p, ok := s.startTransfer(w, r, "files_put", m)
	if !ok {
		return
	}
	defer s.files.drop(id)
	t := PanelTransfer{At: time.Now(), Who: userOf(r), Received: true, Path: p, Bytes: m.size, Via: "Panel"}
	msg := ""
	wait := time.NewTimer(agentWait)
	defer wait.Stop()
	for waiting := true; waiting; {
		select {
		case msg = <-m.result:
			waiting = false
		case <-r.Context().Done():
			msg, waiting, t.Stopped = stoppedMsg, false, true
		case <-wait.C:
			// Only the start is timed: a big file takes as long as it takes.
			s.files.mu.Lock()
			taken := m.taken
			m.taken = true
			s.files.mu.Unlock()
			if !taken {
				msg, waiting = s.serverName()+" didn't answer", false
			}
		}
	}
	undo := (*ActionReq)(nil)
	if msg != "" {
		t.Failed, t.Error, t.Bytes = true, sentence(msg), 0
	} else {
		undo = &ActionReq{Action: "files_delete", Args: map[string]string{"file": p}}
	}
	s.files.remember(t)
	e := AuditEntry{Who: t.Who, What: "Uploaded " + p + via(r.Context()), Area: people.Files, Result: t.Error, UndoAction: undo}
	if undo != nil {
		e.Undo = "Delete " + p
	} else {
		e.What += t.ended()
	}
	s.record(e)
	if msg != "" {
		http.Error(w, t.Error, http.StatusConflict)
		return
	}
	writeJSON(w, t)
}

// attachment is the header that has a browser save a download under name.
// The name goes twice: plainly, for old browsers, and spelled out byte by
// byte (RFC 5987), which every current one takes first and as it is. The
// plain form alone loses a name like "50%20off.txt": browsers read its %20
// as a space.
func attachment(name string) string {
	const keep = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!#$&+-.^_`|~"
	plain, exact := make([]byte, 0, len(name)), make([]byte, 0, len(name))
	for i := range len(name) {
		c := name[i]
		if strings.IndexByte(keep, c) >= 0 {
			plain, exact = append(plain, c), append(exact, c)
			continue
		}
		exact = fmt.Appendf(exact, "%%%02X", c)
		if c < ' ' || c > '~' || c == '"' || c == '\\' || c == '%' {
			c = '_'
		}
		plain = append(plain, c)
	}
	return `attachment; filename="` + string(plain) + `"; filename*=UTF-8''` + string(exact)
}

// sentence starts a message with a capital letter.
func sentence(s string) string {
	if s == "" || strings.HasPrefix(s, "/") {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (s *Server) agentFileGet(w http.ResponseWriter, r *http.Request) {
	m := s.files.take(r.PathValue("id"), true)
	if m == nil {
		http.Error(w, "no such transfer", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(m.size, 10))
	if _, err := io.Copy(w, m.upload); err != nil {
		panic(http.ErrAbortHandler)
	}
}

func (s *Server) agentFilePost(w http.ResponseWriter, r *http.Request) {
	m := s.files.take(r.PathValue("id"), false)
	if m == nil || r.ContentLength < 0 && !m.stream {
		http.Error(w, "no such transfer", http.StatusNotFound)
		return
	}
	in := incoming{body: r.Body, size: r.ContentLength, done: make(chan struct{})}
	in.whole, _ = strconv.ParseInt(r.Header.Get(files.WholeHeader), 10, 64)
	if m.stream {
		// Otherwise the answer waits for more of the stream, and the agent
		// never hears that the copy was stopped.
		_ = http.NewResponseController(w).EnableFullDuplex()
	}
	ctx, cancel := context.WithTimeout(r.Context(), agentWait)
	defer cancel()
	select {
	case m.download <- in:
		<-in.done // the browser's handler reads r.Body until then
		w.WriteHeader(http.StatusNoContent)
	case <-ctx.Done():
		http.Error(w, "nobody is waiting for it", http.StatusGone)
	}
}

func (s *Server) agentFileDone(w http.ResponseWriter, r *http.Request) {
	msg := ""
	if err := r.ParseForm(); err != nil {
		msg = fmt.Sprintf("bad answer from the server: %v", err)
	} else if msg = r.PostForm.Get("error"); len(msg) > 500 {
		msg = msg[:500]
	}
	if m := s.files.get(r.PathValue("id")); m != nil {
		select {
		case m.result <- msg:
		default:
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
