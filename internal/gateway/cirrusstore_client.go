package gateway

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"

	"cirrusux/internal/githost"
)

// newStoreClient fetches catalogues: through HTTPS_PROXY if set, https
// only, redirects included.
func newStoreClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" || len(via) > 5 {
				return errors.New("redirected off https, or too often")
			}
			return nil
		},
	}
}

// errPreviewInside is what a source check answers for an address on this
// machine or its network.
var errPreviewInside = errors.New("that address points inside your own network. Set CIRRUS_STORE_PREVIEW_PRIVATE=1 in gateway.env to check a source there")

// newPreviewClient fetches a source someone typed into Add a source. Root
// chose the trusted sources; this one is whatever a signed-in person asks
// for, so, like a Git import, it connects to nothing on this machine or
// its network unless allowPrivate is set (CIRRUS_STORE_PREVIEW_PRIVATE).
// The check is on the address actually dialled, so a redirect or a name
// that resolves inside is refused too.
func newPreviewClient(allowPrivate bool) *http.Client {
	c := newStoreClient()
	if allowPrivate {
		return c
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || githost.InsideNetwork(ap.Addr().Unmap()) {
			return errPreviewInside
		}
		return nil
	}}
	c.Transport = previewTransport{
		direct:  &http.Transport{DialContext: dialer.DialContext},
		proxied: &http.Transport{Proxy: http.ProxyFromEnvironment},
	}
	return c
}

// previewTransport checks where a request really goes. Direct, that is the
// address dialled. Through HTTPS_PROXY the proxy does the connecting, so
// the name is looked up here first and refused if any address is inside.
type previewTransport struct{ direct, proxied http.RoundTripper }

func (t previewTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if via, err := http.ProxyFromEnvironment(req); err != nil || via == nil {
		return t.direct.RoundTrip(req)
	}
	addrs, err := net.DefaultResolver.LookupNetIP(req.Context(), "ip", req.URL.Hostname())
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if githost.InsideNetwork(a.Unmap()) {
			return nil, errPreviewInside
		}
	}
	return t.proxied.RoundTrip(req)
}
