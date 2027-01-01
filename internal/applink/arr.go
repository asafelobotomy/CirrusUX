package applink

import (
	"context"
	"net/http"
	"net/url"
)

// arrAPI is where each app of the Sonarr family has its API.
var arrAPI = map[string]string{"sonarr": "/api/v3", "radarr": "/api/v3", "lidarr": "/api/v1"}

// SABnzbd's own categories, for each app's downloads. qBittorrent has none:
// the apps make theirs, under the names they suggest.
var sabCategory = map[string]struct{ field, name string }{
	"sonarr": {"tvCategory", "tv"}, "radarr": {"movieCategory", "movies"}, "lidarr": {"musicCategory", "audio"},
}

// downloadClient links an app to qBittorrent or SABnzbd.
func (c Client) downloadClient(ctx context.Context, arr, target App, again bool) error {
	kind, first := "QBittorrent", map[string]any{}
	if target.ID == "sabnzbd" {
		kind = "Sabnzbd"
		cat := sabCategory[arr.ID]
		first[cat.field] = cat.name
		// SABnzbd makes its categories when they are first asked for, and
		// not when an app looks them up in its settings.
		if err := c.do(ctx, target, http.MethodPost, "/api", url.Values{"mode": {"get_cats"}, "output": {"json"}, "apikey": {target.Key}}, nil); err != nil {
			return err
		}
	}
	return c.put(ctx, arr, arrAPI[arr.ID]+"/downloadclient", kind, target.Name,
		func(r resource) bool { return r.field("host") == target.ID },
		map[string]any{"host": target.ID, "port": target.Port, "apiKey": target.Key}, first, again)
}

// application links Prowlarr to an app that gets its indexers from it.
func (c Client) application(ctx context.Context, prowlarr, target App, again bool) error {
	kind := map[string]string{"sonarr": "Sonarr", "radarr": "Radarr", "lidarr": "Lidarr"}[target.ID]
	return c.put(ctx, prowlarr, "/api/v1/applications", kind, target.Name,
		func(r resource) bool { return hostIs(r.field("baseUrl"), target.ID) },
		map[string]any{"prowlarrUrl": prowlarr.inside(), "baseUrl": target.inside(), "apiKey": target.Key}, nil, again)
}

// Library is what an app in the Sonarr family files its finds with.
type Library struct {
	Folder      string // as the app sees it; "" when it has none yet
	ProfileID   int
	ProfileName string
}

type named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func (c Client) list(ctx context.Context, a App, what string) ([]named, error) {
	var out []named
	return out, c.do(ctx, a, http.MethodGet, arrAPI[a.ID]+"/"+what, nil, &out)
}

// Library reads an app's first folder and its quality profile: HD-1080p,
// else the first.
func (c Client) Library(ctx context.Context, arr App) (Library, error) {
	var l Library
	folders, err := c.list(ctx, arr, "rootfolder")
	if err != nil {
		return l, err
	}
	if len(folders) > 0 {
		l.Folder = folders[0].Path
	}
	profiles, err := c.list(ctx, arr, "qualityprofile")
	for i, p := range profiles {
		if i == 0 || p.Name == "HD-1080p" {
			l.ProfileID, l.ProfileName = p.ID, p.Name
		}
	}
	return l, err
}

// SetFolder gives an app without a library folder this one.
func (c Client) SetFolder(ctx context.Context, arr App, folder string) error {
	in := map[string]any{"path": folder}
	if arr.ID == "lidarr" {
		l, err := c.Library(ctx, arr)
		if err != nil {
			return err
		}
		about, err := c.list(ctx, arr, "metadataprofile")
		if err != nil {
			return err
		}
		in["name"], in["defaultQualityProfileId"], in["defaultTags"] = "Music", l.ProfileID, []int{}
		in["defaultMonitorOption"], in["defaultNewItemMonitorOption"] = "all", "all"
		if len(about) > 0 {
			in["defaultMetadataProfileId"] = about[0].ID
		}
	}
	return c.do(ctx, arr, http.MethodPost, arrAPI[arr.ID]+"/rootfolder", in, nil)
}
