// Package offsite copies finished system backups to a second place: another
// machine over SFTP, or a bucket that speaks S3. The archives are encrypted
// with age before they are written, so the other place only ever holds what
// it can't read. rclone does the moving; this decides what moves.
//
// It is off until the owner fills it in. The settings stay in Dir, which
// only root reads; the SSH key made for it and the bucket's secret key are
// there too, locked with root's key (internal/seal).
package offsite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"cirrusux/internal/fsutil"
	"cirrusux/internal/seal"
)

// Dir holds the settings, keys and last result.
const Dir = "/var/lib/cirrusux/backup-copy"

const (
	SFTP = "sftp"
	S3   = "s3"
)

// Settings say where copies go.
type Settings struct {
	Kind string `json:"kind"` // sftp or s3
	// SFTP
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	User string `json:"user,omitempty"`
	// S3
	Endpoint  string `json:"endpoint,omitempty"`
	Region    string `json:"region,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	// Folder holds the copies there. For SFTP it starts at the account's
	// home, or at / if it begins with one.
	Folder string `json:"folder,omitempty"`
	// Keep is how many copies stay there; 0 keeps all.
	Keep int `json:"keep"`
}

// Request is what the agent leaves for the helper: the settings, and the
// bucket's secret key ("" keeps the one there is).
type Request struct {
	Settings
	Secret string `json:"secret,omitempty"`
}

var (
	hostRe   = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	userRe   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)
	bucketRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	regionRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,40}$`)
	keyRe    = regexp.MustCompile(`^[A-Za-z0-9_./+=-]{3,256}$`)
	folderRe = regexp.MustCompile(`^/?[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

const maxKeep = 1000

// Check refuses settings that couldn't work or that would mean something
// else to rclone or ssh.
func (s Settings) Check() error {
	if s.Keep < 0 || s.Keep > maxKeep {
		return fmt.Errorf("keep 1 to %d copies, or 0 for all", maxKeep)
	}
	if s.Folder != "" && (len(s.Folder) > 300 || !folderRe.MatchString(s.Folder) || slices.Contains(strings.Split(s.Folder, "/"), "..")) {
		return errors.New("the folder may hold letters, digits, dots, dashes and underscores, with / between folders")
	}
	switch s.Kind {
	case SFTP:
		if !hostRe.MatchString(s.Host) && net.ParseIP(s.Host) == nil {
			return errors.New("the address must be a name or an IP address, such as nas.example.net")
		}
		if s.Port < 1 || s.Port > 65535 {
			return errors.New("the port must be 1 to 65535")
		}
		if !userRe.MatchString(s.User) {
			return errors.New("that isn't an account name")
		}
		if s.Folder == "" {
			return errors.New("name a folder for the copies")
		}
		if s.Endpoint+s.Region+s.Bucket+s.AccessKey != "" {
			return errors.New("an SFTP copy has no bucket")
		}
	case S3:
		u, err := url.Parse(s.Endpoint)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" ||
			(!hostRe.MatchString(u.Hostname()) && net.ParseIP(u.Hostname()) == nil) {
			return errors.New("the endpoint must be an address such as https://s3.example.com")
		}
		if !bucketRe.MatchString(s.Bucket) {
			return errors.New("that isn't a bucket name")
		}
		if s.Region != "" && !regionRe.MatchString(s.Region) {
			return errors.New("that isn't a region")
		}
		if !keyRe.MatchString(s.AccessKey) {
			return errors.New("that isn't an access key ID")
		}
		if strings.HasPrefix(s.Folder, "/") {
			return errors.New("a folder in a bucket doesn't start with /")
		}
		if s.Host+s.User != "" || s.Port != 0 {
			return errors.New("a copy to a bucket has no SFTP address")
		}
	default:
		return errors.New("copies go to sftp or s3")
	}
	return nil
}

// Check checks a whole request.
func (q Request) Check() error {
	if err := q.Settings.Check(); err != nil {
		return err
	}
	if q.Secret != "" && (q.Kind != S3 || !keyRe.MatchString(q.Secret)) {
		return errors.New("that isn't a secret access key")
	}
	return nil
}

// ParseRequest reads and checks a request the agent left.
func ParseRequest(b []byte) (Request, error) {
	var q Request
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return q, errors.New("the request can't be read") // never quote it: it may hold the key
	}
	return q, q.Check()
}

// Where names the place for people.
func (s Settings) Where() string {
	if s.Kind == S3 {
		u, _ := url.Parse(s.Endpoint)
		host := s.Endpoint
		if u != nil && u.Host != "" {
			host = u.Host
		}
		return strings.TrimSuffix(s.Bucket+"/"+s.Folder, "/") + " on " + host
	}
	return s.Folder + " on " + s.Host
}

// Last is how the latest copy went.
type Last struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	OK     bool      `json:"ok"`
	Copied int       `json:"copied"`
	Bytes  int64     `json:"bytes"`
	// Kept is how many copies are there now.
	Kept  int    `json:"kept"`
	Error string `json:"error,omitempty"`
}

// Status is what the panel shows.
type Status struct {
	Settings *Settings `json:"settings,omitempty"`
	Where    string    `json:"where,omitempty"`
	// PublicKey is the SFTP key's public half, for the other machine's
	// authorized_keys; HostKey the fingerprint that machine showed.
	PublicKey string `json:"publicKey,omitempty"`
	HostKey   string `json:"hostKey,omitempty"`
	Running   bool   `json:"running,omitempty"`
	Last      *Last  `json:"last,omitempty"`
}

// Run runs a tool with extra environment and returns its stdout; errors
// carry the last of its stderr.
type Run func(ctx context.Context, env []string, name string, args ...string) ([]byte, error)

// Store is the folder of settings, with the tools that use it.
type Store struct {
	Dir string
	Run Run
	Now func() time.Time
	// Box opens root's box, which locks the two secrets.
	Box func() (*seal.Box, error)
}

func (st Store) file(name string) string { return filepath.Join(st.Dir, name) }

const (
	settingsFile = "settings.json"
	secretFile   = "secret"
	keyFile      = "id_ed25519"
	hostsFile    = "known_hosts"
	lastFile     = "last.json"
)

func readJSON[T any](path string) *T {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v := new(T)
	if json.Unmarshal(b, v) != nil {
		return nil
	}
	return v
}

// Settings are the saved ones, nil when copying is off.
func (st Store) Settings() *Settings { return readJSON[Settings](st.file(settingsFile)) }

// Status reads everything the panel shows. It asks no other machine.
func (st Store) Status(ctx context.Context) Status {
	s := st.Settings()
	if s == nil {
		return Status{}
	}
	out := Status{Settings: s, Where: s.Where(), Last: readJSON[Last](st.file(lastFile))}
	if s.Kind == SFTP {
		b, _ := os.ReadFile(st.file(keyFile + ".pub"))
		out.PublicKey = strings.TrimSpace(string(b))
		if b, err := st.Run(ctx, nil, "ssh-keygen", "-l", "-f", st.file(hostsFile)); err == nil {
			// "256 SHA256:… host (ED25519)", a line per key.
			if f := strings.Fields(string(b)); len(f) > 1 {
				out.HostKey = f[1]
			}
		}
	}
	return out
}

// Set saves new settings. For SFTP it makes the key once and asks the other
// machine for its host key, which every later copy insists on.
func (st Store) Set(ctx context.Context, q Request) error {
	if err := q.Check(); err != nil {
		return err
	}
	if err := os.MkdirAll(st.Dir, 0o700); err != nil {
		return err
	}
	old := st.Settings()
	switch q.Kind {
	case SFTP:
		if _, err := os.Stat(st.file(keyFile)); err != nil {
			if err := st.newKey(); err != nil {
				return fmt.Errorf("making the key: %w", err)
			}
		}
		if old == nil || old.Kind != SFTP || old.Host != q.Host || old.Port != q.Port || !st.has(hostsFile) {
			out, err := st.Run(ctx, nil, "ssh-keyscan", "-T", "8", "-t", "ed25519,ecdsa,rsa", "-p", strconv.Itoa(q.Port), "--", q.Host)
			hosts := hostKeys(string(out))
			if hosts == "" {
				return fmt.Errorf("%s doesn't answer as an SFTP server on port %d%s", q.Host, q.Port, because(err))
			}
			if err := fsutil.WriteFile(st.file(hostsFile), []byte(hosts+"\n"), 0o600); err != nil {
				return err
			}
		}
		_ = os.Remove(st.file(secretFile))
	case S3:
		if q.Secret != "" {
			if err := st.writeSecret(secretFile, []byte(q.Secret)); err != nil {
				return err
			}
		} else if old == nil || old.Kind != S3 || old.AccessKey != q.AccessKey || old.Endpoint != q.Endpoint || !st.has(secretFile) {
			return errors.New("fill in the secret access key")
		}
	}
	if old != nil && old.Where() != q.Where() {
		_ = os.Remove(st.file(lastFile)) // it was about the other place
	}
	return fsutil.WriteJSON(st.file(settingsFile), q.Settings, 0o600)
}

// Off forgets the place and its secrets. Copies already there stay there.
// The SSH key stays too, so switching on again needs no new one.
func (st Store) Off() error {
	for _, f := range []string{settingsFile, secretFile, hostsFile, lastFile} {
		if err := os.Remove(st.file(f)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (st Store) has(name string) bool {
	fi, err := os.Stat(st.file(name))
	return err == nil && fi.Size() > 0
}

// hostKeys are ssh-keyscan's key lines, the strongest kind first. All are
// kept: rclone picks which kind it asks for, and refuses one it can't find.
func hostKeys(out string) string {
	var keys []string
	for _, kind := range []string{"ssh-ed25519", "ecdsa-sha2-nistp256", "ssh-rsa"} {
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) == 3 && f[1] == kind {
				keys = append(keys, strings.Join(f, " "))
			}
		}
	}
	return strings.Join(keys, "\n")
}

func because(err error) string {
	if err == nil {
		return ""
	}
	return ": " + err.Error()
}
