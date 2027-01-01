package applink

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// bazarrLink is Bazarr's own side of its link to Sonarr or Radarr.
type bazarrLink struct {
	on bool
	ip string
}

// ours: it is on, and points to the app on this server.
func (l bazarrLink) ours(target App) bool { return l.on && l.ip == target.ID }

func (c Client) bazarrHas(ctx context.Context, bazarr, target App) (bazarrLink, error) {
	var all map[string]any
	if err := c.do(ctx, bazarr, http.MethodGet, "/api/system/settings", nil, &all); err != nil {
		return bazarrLink{}, err
	}
	general, _ := all["general"].(map[string]any)
	its, _ := all[target.ID].(map[string]any)
	on, _ := general["use_"+target.ID].(bool)
	ip, _ := its["ip"].(string)
	return bazarrLink{on, ip}, nil
}

func (c Client) bazarrSet(ctx context.Context, bazarr App, v url.Values) error {
	return c.do(ctx, bazarr, http.MethodPost, "/api/system/settings", v, nil)
}

func (c Client) bazarr(ctx context.Context, bazarr, target App, again bool) error {
	have, err := c.bazarrHas(ctx, bazarr, target)
	if err != nil || have.on && !have.ours(target) || !have.on && again {
		return err // one on another server, or turned off: the owner's choice
	}
	s := "settings-" + target.ID + "-"
	return c.bazarrSet(ctx, bazarr, url.Values{
		"settings-general-use_" + target.ID: {"true"},
		s + "ip":                            {target.ID}, s + "port": {strconv.Itoa(target.Port)}, s + "apikey": {target.Key},
	})
}
