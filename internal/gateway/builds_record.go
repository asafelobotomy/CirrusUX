package gateway

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cirrusux/internal/build"
	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
	"cirrusux/internal/sshsig"
)

// Build records (docs/BUILDS.md). When a passed build's kept files
// arrive, the gateway writes down what was built from what (repository,
// commit, pipeline, each file's SHA-256) and signs that with its own key,
// in the form `ssh-keygen -Y verify` checks. It stands where GitHub's
// build attestations did: someone holding a file can check that this
// server built it from that commit.

// RecordNamespace is the signature's namespace, for ssh-keygen's -n.
const RecordNamespace = "cirrusux-build"

type recordFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type buildRecord struct {
	Version   int          `json:"cirrusuxBuildRecord"`
	Server    string       `json:"server"`
	Repo      string       `json:"repository"`
	Ref       string       `json:"ref"`
	Tag       bool         `json:"tag"`
	Commit    string       `json:"commit"`
	Pipeline  string       `json:"pipeline"`
	Build     string       `json:"build"`
	StartedBy string       `json:"startedBy"` // push, schedule or hand
	Finished  time.Time    `json:"finished"`
	Files     []recordFile `json:"files"`
}

type buildKey struct {
	path string
	box  *seal.Box
	once sync.Once
	key  ed25519.PrivateKey
	err  error
}

// get is the gateway's signing key, made the first time it is needed.
func (k *buildKey) get() (ed25519.PrivateKey, error) {
	k.once.Do(func() {
		raw, err := k.box.ReadFile(k.path, secretBuildKey)
		if err == nil {
			seed, derr := hex.DecodeString(string(raw))
			if derr != nil || len(seed) != ed25519.SeedSize {
				k.err = errors.New("the build signing key isn't readable; move " + k.path + " away to make a new one")
				return
			}
			k.key = ed25519.NewKeyFromSeed(seed)
			return
		}
		if !errors.Is(err, os.ErrNotExist) {
			k.err = err
			return
		}
		seed := make([]byte, ed25519.SeedSize)
		_, _ = rand.Read(seed)
		if k.err = k.box.WriteFile(k.path, secretBuildKey, []byte(hex.EncodeToString(seed))); k.err == nil {
			k.key = ed25519.NewKeyFromSeed(seed)
		}
	})
	return k.key, k.err
}

func (b *buildStore) recordPath(id string) string { return filepath.Join(b.dir, id+".record.json") }

// packFiles calls fn for each file in a pack of kept files.
func packFiles(path string, fn func(h *tar.Header, r io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := fn(h, tr); err != nil {
			return err
		}
	}
}

// signRecord writes and signs the record of a passed build whose files
// have arrived, and reports whether it did.
func (s *Server) signRecord(run BuildRun) bool {
	if run.State != build.Passed || !run.ArtifactsReady || run.Finished == nil {
		return false
	}
	rec := buildRecord{Version: 1, Server: s.serverName(), Repo: run.Repo, Ref: run.Ref, Tag: run.Tag, Commit: run.Commit,
		Pipeline: ".cirrus/build.yml", Build: run.ID, StartedBy: "hand", Finished: run.Finished.UTC().Truncate(time.Second)}
	if run.File != "" {
		rec.Pipeline = ".cirrus/" + run.File + ".yml"
	}
	switch {
	case run.Auto && run.Who == scheduleWho:
		rec.StartedBy = "schedule"
	case run.Auto:
		rec.StartedBy = "push"
	}
	err := packFiles(s.builds.artifactsPath(run.ID), func(h *tar.Header, r io.Reader) error {
		sum := sha256.New()
		n, err := io.Copy(sum, r)
		rec.Files = append(rec.Files, recordFile{Path: h.Name, Size: n, SHA256: hex.EncodeToString(sum.Sum(nil))})
		return err
	})
	key, kerr := s.mirror.buildKey.get()
	if err = errors.Join(err, kerr); err == nil {
		var text []byte
		if text, err = json.MarshalIndent(rec, "", "  "); err == nil {
			text = append(text, '\n')
			path := s.builds.recordPath(run.ID)
			if err = fsutil.WriteFile(path+".sig", sshsig.Sign(key, RecordNamespace, text), 0o600); err == nil {
				err = fsutil.WriteFile(path, text, 0o600)
			}
		}
	}
	if err != nil {
		slog.Error("build record", "build", run.ID, "err", err)
		return false
	}
	_, _ = s.builds.update(run.ID, func(b *BuildRun) error { b.Record = true; return nil })
	return true
}

// buildRecordGet serves a build's record, or its signature.
func (s *Server) buildRecordGet(w http.ResponseWriter, r *http.Request) {
	b, ok := s.builds.get(r.PathValue("id"))
	if !ok || !b.Record {
		http.Error(w, "that build has no signed record", http.StatusNotFound)
		return
	}
	path, name, typ := s.builds.recordPath(b.ID), recordName, "application/json"
	if r.PathValue("part") == "sig" {
		path, name, typ = path+".sig", name+".sig", "text/plain; charset=utf-8"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "that build has no signed record", http.StatusNotFound)
		return
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(raw)
}

// signerLine is the line for ssh-keygen's allowed signers file.
func (s *Server) signerLine() (string, error) {
	key, err := s.mirror.buildKey.get()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s namespaces=%q %s", recordSigner, RecordNamespace, sshsig.PublicKey(key.Public().(ed25519.PublicKey))), nil
}

// recordSigner is the name the key goes by, for ssh-keygen's -I.
const recordSigner = "cirrusux-builds"

func (s *Server) buildKeyGet(w http.ResponseWriter, _ *http.Request) {
	line, err := s.signerLine()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"signer": recordSigner, "namespace": RecordNamespace, "allowedSigners": line})
}
