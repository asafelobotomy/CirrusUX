package gateway

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"cirrusux/internal/githost"
)

// newStoreClient fetches catalogues: through HTTPS_PROXY if set, https
// only, and a redirect only within the host it asked. A catalogue's files
// are static; one that sends the gateway elsewhere isn't followed there.
func newStoreClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) > 5 || req.URL.Host != via[0].URL.Host {
				return errors.New("redirected off https, to another host, or too often")
			}
			return nil
		},
	}
}

// errPreviewInside is what a source check answers for an address on this
// machine or its network.
var errPreviewInside = errors.New("that address points inside your own network. Set CIRRUS_STORE_PREVIEW_PRIVATE=1 in gateway.env to check a source there")

// errRegistryInside is the same for an image's registry.
var errRegistryInside = errors.New("that registry is inside your own network. Set CIRRUS_REGISTRY_PRIVATE=1 in gateway.env to ask a registry there")

// newPreviewClient fetches a source someone typed into Add a source. Root
// chose the trusted sources; this one is whatever a signed-in person asks
// for, so, like a Git import, it connects to nothing on this machine or
// its network unless allowPrivate is set (CIRRUS_STORE_PREVIEW_PRIVATE).
// The check is on the address actually dialled, so a redirect or a name
// that resolves inside is refused too.
func newPreviewClient(allowPrivate bool) *http.Client {
	c := newStoreClient()
	// A source being checked may still redirect to another host (a project
	// page that moved); each hop is held to the same rule.
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("redirected off https, or too often")
		}
		return nil
	}
	if !allowPrivate {
		c.Transport = outsideOnly(errPreviewInside, true)
	}
	return c
}

// newRegistryClient asks image registries about versions. The image's name
// comes from a definition or from what the owner typed, and a registry may
// name a token address of its own, so it gets the same rule: nothing on
// this machine or its network unless allowPrivate (CIRRUS_REGISTRY_PRIVATE).
func newRegistryClient(allowPrivate bool) *http.Client {
	c := &http.Client{Timeout: 30 * time.Second}
	if !allowPrivate {
		c.Transport = outsideOnly(errRegistryInside, false)
	}
	return c
}

// outsideOnly is a transport that reaches nothing inside. pin: through a
// proxy, connect to the very address that was checked (see RoundTrip).
func outsideOnly(inside error, pin bool) http.RoundTripper {
	dialer := &net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || githost.InsideNetwork(ap.Addr().Unmap()) {
			return inside
		}
		return nil
	}}
	return outsideTransport{direct: &http.Transport{DialContext: dialer.DialContext}, proxied: &http.Transport{Proxy: http.ProxyFromEnvironment}, inside: inside, pin: pin}
}

// outsideTransport checks where a request really goes. Direct, that is the
// address dialled. Through HTTPS_PROXY the proxy does the connecting, so
// the name is looked up here first and refused if any address is inside.
// With pin, the proxy is then asked for that address itself, not the name:
// a name that answers differently the second time gets nowhere new.
type outsideTransport struct {
	direct, proxied http.RoundTripper
	inside          error
	pin             bool
}

func (t outsideTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if via, err := http.ProxyFromEnvironment(req); err != nil || via == nil {
		return t.direct.RoundTrip(req)
	}
	host := req.URL.Hostname()
	addrs, err := net.DefaultResolver.LookupNetIP(req.Context(), "ip", host)
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if githost.InsideNetwork(a.Unmap()) {
			return nil, t.inside
		}
	}
	if !t.pin || len(addrs) == 0 || req.URL.Scheme != "https" {
		return t.proxied.RoundTrip(req)
	}
	port := req.URL.Port()
	if port == "" {
		port = "443"
	}
	to := req.Clone(req.Context())
	to.Host = req.URL.Host
	to.URL.Host = net.JoinHostPort(addrs[0].Unmap().String(), port)
	// One connection per request: the certificate is checked against the
	// name, which differs from request to request.
	tr := &http.Transport{Proxy: http.ProxyFromEnvironment, TLSClientConfig: &tls.Config{ServerName: host}, DisableKeepAlives: true}
	return tr.RoundTrip(to)
}
