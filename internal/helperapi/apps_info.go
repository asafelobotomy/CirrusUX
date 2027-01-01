package helperapi

import (
	"slices"

	"cirrusux/internal/catalogue"
	"cirrusux/internal/store"
	"cirrusux/internal/tailnet"
)

// AppsInfo is what an install will use on this server: the same facts the
// helper's jobs resolve apps with, so the panel's preview matches.
type AppsInfo struct {
	Runtime    string         `json:"runtime"`
	AppsDir    string         `json:"appsDir"`
	MediaRoots []string       `json:"mediaRoots"`
	Bind       string         `json:"bind,omitempty"`
	Names      []string       `json:"names,omitempty"` // the server's own, for {{hosts}}
	TZ         string         `json:"tz"`
	UID        int            `json:"uid"`
	GID        int            `json:"gid"`
	Groups     map[string]int `json:"groups"`
	// AppArmor is catalogue.Host's.
	AppArmor string `json:"appArmor,omitempty"`
	// Sources are the CirrusStore catalogues the helper trusts, with their
	// keys: the gateway checks what it fetches against them, and the
	// helper checks every install again.
	Sources []store.Info `json:"sources"`
	// OwnApps: root allows apps the owner described themselves.
	OwnApps bool `json:"ownApps,omitempty"`
	// Places are where apps' data and cache may go, AppsDir first.
	Places []Place `json:"places,omitempty"`
	// Registries are root's sign-ins for private images, without tokens.
	Registries []Registry `json:"registries,omitempty"`
	// Tailnet is whether apps can have an HTTPS address there.
	Tailnet *tailnet.Info `json:"tailnet,omitempty"`
}

// Place is a folder for apps' own files.
type Place struct {
	Path string `json:"path"`
	Free uint64 `json:"free"` // bytes left on its disk
	// BackedUp: the nightly backup takes it.
	BackedUp bool `json:"backedUp,omitempty"`
	// Problem is why it can't be used now.
	Problem string `json:"problem,omitempty"`
}

// Host is what these facts say an install resolves an app with.
func (i AppsInfo) Host() catalogue.Host {
	h := catalogue.Host{AppsDir: i.AppsDir, TZ: i.TZ, UID: i.UID, GID: i.GID, Groups: i.Groups, MediaRoots: i.MediaRoots, BindAddress: i.Bind, AppArmor: i.AppArmor, Names: slices.Clone(i.Names)}
	if i.Tailnet != nil {
		h.TailnetName = i.Tailnet.Name
		if h.TailnetName != "" {
			h.Names = append(h.Names, h.TailnetName)
		}
	}
	for _, p := range i.Places {
		if p.Path != i.AppsDir {
			h.Places = append(h.Places, p.Path)
		}
	}
	return h
}
