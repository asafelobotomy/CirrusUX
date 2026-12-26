package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/people"
)

// What the file manager shows in the page itself: pictures, films and
// music, thumbnails, and how much folders hold. All of it comes from the
// server over the same path as a download (files_http.go).

// viewTypes are the files that may be shown, by their ending, and what the
// browser is told they are. Anything a browser could run as a page of the
// panel's stays out; an SVG gets a policy that lets it run nothing.
// web/src/lib/files/media.ts has the same list (a test compares them).
var viewTypes = map[string]string{
	"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif", "webp": "image/webp",
	"avif": "image/avif", "bmp": "image/bmp", "svg": "image/svg+xml", "heic": "image/heic", "tif": "image/tiff", "tiff": "image/tiff",
	"mp4": "video/mp4", "m4v": "video/mp4", "mov": "video/mp4", "webm": "video/webm", "mkv": "video/x-matroska", "ogv": "video/ogg",
	"mp3": "audio/mpeg", "m4a": "audio/mp4", "m4b": "audio/mp4", "aac": "audio/aac", "flac": "audio/flac",
	"ogg": "audio/ogg", "oga": "audio/ogg", "opus": "audio/ogg", "wav": "audio/wav",
}

// A player asks for "the rest of the film" and then stops reading when it
// has enough. It gets a part, and asks for the next: nothing is left
// waiting on the server while a film is paused. Parts of music are smaller,
// since a part is also what keeps the server awake.
const (
	videoPart = 16 << 20
	audioPart = 2 << 20
	maxThumb  = 2 << 20
	maxSizes  = 16 << 20
	// lookedFor is how long looking at the same thing again is one entry in
	// Activity.
	lookedFor = time.Hour
)

// byteRange reads a Range header with one range in it. Anything else is
// answered with the whole file, as the standard allows. from is below zero
// for the last bytes; length is 0 for all the rest.
func byteRange(h string) (from, length int64, ok bool) {
	h, isBytes := strings.CutPrefix(h, "bytes=")
	a, b, dash := strings.Cut(h, "-")
	if !isBytes || !dash {
		return 0, 0, false
	}
	num := func(s string) (int64, bool) {
		n, err := strconv.ParseUint(strings.TrimSpace(s), 10, 62)
		return int64(n), err == nil
	}
	if strings.TrimSpace(a) == "" {
		n, ok := num(b)
		return -n, 0, ok && n > 0
	}
	from, ok = num(a)
	if !ok || strings.TrimSpace(b) == "" {
		return from, 0, ok
	}
	to, ok := num(b)
	return from, to - from + 1, ok && to >= from
}

func (s *Server) fileView(w http.ResponseWriter, r *http.Request) {
	kind := viewTypes[ending(r.URL.Query().Get("path"))]
	if kind == "" {
		http.Error(w, "That kind of file can't be shown here. Download it instead.", http.StatusUnsupportedMediaType)
		return
	}
	h := w.Header()
	from, length, part := byteRange(r.Header.Get("Range"))
	m := &moving{}
	if part {
		most := int64(videoPart)
		if strings.HasPrefix(kind, "audio/") {
			most = audioPart
		}
		if length == 0 || length > most {
			length = most
		}
		m.args = map[string]string{"from": strconv.FormatInt(from, 10), "length": strconv.FormatInt(length, 10)}
	}
	in, p, ok := s.fetched(w, r, "files_part", m)
	if !ok {
		return
	}
	defer close(in.done)
	h.Set("Accept-Ranges", "bytes")
	if part && in.size == 0 && in.whole > 0 {
		h.Set("Content-Range", "bytes */"+strconv.FormatInt(in.whole, 10))
		http.Error(w, "The file ends before that", http.StatusRequestedRangeNotSatisfiable)
		return
	}
	s.looked(r, p, r.URL.Query().Get("for") == "thumb")
	h.Set("Content-Type", kind)
	h.Set("Content-Length", strconv.FormatInt(in.size, 10))
	h.Set("Content-Disposition", "inline")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "no-store")
	if part && in.whole > 0 {
		if from < 0 {
			from = max(0, in.whole+from)
		}
		h.Set("Content-Range", "bytes "+strconv.FormatInt(from, 10)+"-"+strconv.FormatInt(from+in.size-1, 10)+"/"+strconv.FormatInt(in.whole, 10))
		w.WriteHeader(http.StatusPartialContent)
	}
	if n, err := io.Copy(w, in.body); err != nil || n != in.size {
		panic(http.ErrAbortHandler) // so the browser knows it is cut short
	}
}

// fetched asks the server for something and waits for it. The caller closes
// what arrives; if nothing does, the browser has its answer already.
func (s *Server) fetched(w http.ResponseWriter, r *http.Request, action string, m *moving) (in incoming, p string, ok bool) {
	if r.Method != http.MethodGet { // HEAD would have the server read a file for nothing
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return in, "", false
	}
	id, p, ok := s.startTransfer(w, r, action, m)
	if !ok {
		return in, p, false
	}
	defer s.files.drop(id)
	in, code, msg := s.arrival(r, m)
	if code != 0 {
		http.Error(w, msg, code)
	}
	return in, p, in.body != nil
}

func ending(p string) string { return strings.ToLower(strings.TrimPrefix(path.Ext(p), ".")) }

// looked writes down what was opened, once an hour at most: a film arrives
// in hundreds of parts. For thumbnails it is their folder.
func (s *Server) looked(r *http.Request, p string, thumb bool) {
	what := "Viewed " + p
	if thumb {
		what = "Showed thumbnails of " + path.Dir(p)
	}
	who, now := userOf(r), time.Now()
	key := who + "\x00" + what
	s.files.mu.Lock()
	again := now.Sub(s.files.seen[key]) < lookedFor
	if !again {
		for k, at := range s.files.seen {
			if now.Sub(at) >= lookedFor {
				delete(s.files.seen, k)
			}
		}
		s.files.seen[key] = now
	}
	s.files.mu.Unlock()
	if !again {
		s.record(AuditEntry{Who: who, What: what + via(r.Context()), Area: people.Files})
	}
}

// fetchAll is fetched for something small enough to check before it is
// passed on.
func (s *Server) fetchAll(w http.ResponseWriter, r *http.Request, action string, most int64) (b []byte, p string, ok bool) {
	in, p, ok := s.fetched(w, r, action, &moving{})
	if !ok {
		return nil, p, false
	}
	defer close(in.done)
	err := errors.New("too long")
	if in.size <= most {
		b, err = io.ReadAll(io.LimitReader(in.body, most))
	}
	if err != nil || int64(len(b)) != in.size {
		http.Error(w, s.serverName()+"'s answer didn't arrive whole", http.StatusBadGateway)
		return nil, p, false
	}
	return b, p, true
}

// fileThumb is a small picture of a big one. The page adds the file's date
// to the address, so the browser may keep it: a changed file has another.
func (s *Server) fileThumb(w http.ResponseWriter, r *http.Request) {
	b, p, ok := s.fetchAll(w, r, "files_thumb", maxThumb)
	if !ok {
		return
	}
	kind := http.DetectContentType(b)
	if kind != "image/jpeg" && kind != "image/png" {
		http.Error(w, s.serverName()+" didn't send a picture", http.StatusBadGateway)
		return
	}
	s.looked(r, p, true)
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Length", strconv.Itoa(len(b)))
	h.Set("Cache-Control", "no-store")
	if r.URL.Query().Get("v") != "" {
		h.Set("Cache-Control", "private, max-age=2592000, immutable")
	}
	_, _ = w.Write(b)
}

// fileSizes is how much a folder and each folder in it hold.
func (s *Server) fileSizes(w http.ResponseWriter, r *http.Request) {
	b, _, ok := s.fetchAll(w, r, "files_sizes", maxSizes)
	if !ok {
		return
	}
	if !json.Valid(b) {
		http.Error(w, s.serverName()+"'s answer couldn't be read", http.StatusBadGateway)
		return
	}
	writeJSON(w, json.RawMessage(b))
}
