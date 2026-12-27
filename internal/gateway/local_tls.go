package gateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cirrusux/internal/seal"
)

// The local address is HTTPS only, so the password never crosses the
// network in the clear. With CIRRUS_LOCAL_TLS_CERT and _KEY it uses your
// own certificate, read again whenever the files change (a renewal needs
// no restart). Without them the gateway makes a self-signed one in
// CIRRUS_DATA_DIR/local-tls/, and at start replaces it a month before it
// runs out.
// Browsers warn about a self-signed certificate once per device: compare
// the fingerprint the gateway logs at start (and the setup prints) with
// the one the browser shows before you accept it.

const (
	selfSignedFor   = 825 * 24 * time.Hour // the most Apple's devices accept
	selfSignedRenew = 30 * 24 * time.Hour
)

// LocalTLS returns the local address's TLS settings and the certificate's
// SHA-256 fingerprint.
func LocalTLS(c Config) (*tls.Config, string, error) {
	certFile, keyFile := c.Local.Cert, c.Local.Key
	if certFile == "" {
		dir := filepath.Join(c.DataDir, "local-tls")
		certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
		dns, ips := localNames(c)
		if err := ensureSelfSigned(c.Box, certFile, keyFile, dns, ips, time.Now()); err != nil {
			return nil, "", fmt.Errorf("making the local address's certificate: %w", err)
		}
	}
	r := &certReloader{cert: certFile, key: keyFile}
	if c.Local.Cert == "" {
		r.box = c.Box
	}
	cert, err := r.get()
	if err != nil {
		return nil, "", err
	}
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) { return r.get() },
	}, Fingerprint(cert.Certificate[0]), nil
}

// Fingerprint is a certificate's SHA-256 as browsers show it.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

type certReloader struct {
	cert, key string
	// box opens the key when it is the gateway's own; nil for a file of
	// the owner's, which is theirs to look after.
	box    *seal.Box
	mu     sync.Mutex
	mod    time.Time
	loaded *tls.Certificate
}

func (r *certReloader) get() (*tls.Certificate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fi, err := os.Stat(r.cert)
	if err != nil {
		if r.loaded != nil {
			return r.loaded, nil // keep serving the last good one
		}
		return nil, err
	}
	if r.loaded == nil || !fi.ModTime().Equal(r.mod) {
		c, err := r.load()
		if err != nil {
			if r.loaded != nil {
				return r.loaded, nil // half-written during a renewal, say
			}
			return nil, fmt.Errorf("the local address's certificate: %w", err)
		}
		r.loaded, r.mod = &c, fi.ModTime()
	}
	return r.loaded, nil
}

func (r *certReloader) load() (tls.Certificate, error) {
	if r.box == nil {
		return tls.LoadX509KeyPair(r.cert, r.key)
	}
	cert, err := os.ReadFile(r.cert)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := r.box.ReadFile(r.key, secretLocalTLS)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(cert, key)
}

// localNames are the names and addresses a self-signed certificate covers:
// this machine's, as the LAN reaches it.
func localNames(c Config) (dns []string, ips []net.IP) {
	seen := map[string]bool{}
	add := func(n string) {
		n = strings.ToLower(strings.TrimSuffix(n, "."))
		if n != "" && !seen[n] && !strings.HasPrefix(n, ".") {
			seen[n] = true
			dns = append(dns, n)
		}
	}
	add("localhost")
	for _, n := range []string{hostname(), c.GatewayName} {
		add(n)
		if n != "" && !strings.Contains(n, ".") {
			add(n + ".local") // mDNS, as most home networks name machines
		}
	}
	for _, h := range c.Hosts {
		add(h)
	}
	ips = []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
				ips = append(ips, n.IP)
			}
		}
	}
	return dns, ips
}

// ensureSelfSigned makes a certificate unless a current one is there.
func ensureSelfSigned(box *seal.Box, certFile, keyFile string, dns []string, ips []net.IP, now time.Time) error {
	if b, err := os.ReadFile(certFile); err == nil {
		if blk, _ := pem.Decode(b); blk != nil {
			if c, err := x509.ParseCertificate(blk.Bytes); err == nil && c.NotAfter.Sub(now) > selfSignedRenew {
				// One whose key can't be opened is of no use: a new one is made.
				if _, err := box.ReadFile(keyFile, secretLocalTLS); err == nil {
					return nil
				}
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(keyFile), 0o700); err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return err
	}
	cn := "CirrusUX"
	if len(dns) > 1 {
		cn = "CirrusUX on " + dns[1]
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: cn, Organization: []string{"CirrusUX (self-signed)"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(selfSignedFor),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dns,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	// The key first, so the certificate never points at a missing one.
	if err := box.WriteFile(keyFile, secretLocalTLS, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})); err != nil {
		return err
	}
	return writeFileAtomic(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}
