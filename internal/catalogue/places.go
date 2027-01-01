package catalogue

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// Where things go. An app's settings are always in its folder in AppsDir.
// Its data and its cache may be on another disk: in Places, folders root
// made for that and only root can change. The owner picks one of them when
// installing, or beforehand for every app (Defaults).

// MayMove reports whether the owner may pick another place for a volume.
func (v Volume) MayMove() bool { return v.Kind == KindData || v.Kind == KindCache }

func (o Options) checkPlaces(a App, h Host) error {
	for name, place := range o.Places {
		if !slices.ContainsFunc(a.AllVolumes(), func(v Volume) bool { return v.Name == name && v.MayMove() }) {
			return fmt.Errorf("no data or cache folder named %q", name)
		}
		if place != h.AppsDir && (!slices.Contains(h.Places, place) || !hostPathRe.MatchString(place) || path.Clean(place) != place) {
			return fmt.Errorf("%s: %s isn't a place for apps' files on this server (APPS_PLACES)", name, place)
		}
	}
	return nil
}

// OwnFolder is where one of the app's own volumes is on the server.
func (o Options) OwnFolder(h Host, id string, v Volume) string {
	place := h.AppsDir
	if p := o.Places[v.Name]; p != "" && v.MayMove() {
		place = p
	}
	return path.Join(place, id, v.Name)
}

// Folder is a kind of media folder apps ask for. An app's media volume with
// the same name starts from it.
type Folder struct {
	Key   string
	Label string
	// under is where it is suggested inside the first media folder, and also
	// other names such a folder goes by.
	under []string
}

// Folders are the kinds the owner can set beforehand. data is what download
// apps get: one folder that holds both the downloads and the library, so a
// finished file moves into the library without being copied. Films and
// series are the library itself, so both are the whole media folder.
var Folders = []Folder{
	{Key: "media", Label: "Films and series"},
	{Key: "music", Label: "Music", under: []string{"music"}},
	{Key: "books", Label: "Books", under: []string{"books", "ebooks"}},
	{Key: "audiobooks", Label: "Audiobooks", under: []string{"audiobooks"}},
	{Key: "podcasts", Label: "Podcasts", under: []string{"podcasts"}},
	{Key: "photos", Label: "Photos", under: []string{"photos", "pictures"}},
	{Key: "data", Label: "Downloads and library"},
	{Key: "sync", Label: "Synced files", under: []string{"sync"}},
}

// SuggestedFolder reports whether name is one such a folder goes by.
func SuggestedFolder(name string) bool {
	return slices.ContainsFunc(Folders, func(f Folder) bool { return slices.Contains(f.under, name) })
}

// Defaults are the owner's choices for apps not installed yet.
type Defaults struct {
	Folders map[string]string `json:"folders"` // Folder.Key → folder
	Data    string            `json:"data"`    // the place for data; "" is AppsDir
	Cache   string            `json:"cache"`
}

// Check checks them against the server.
func (d Defaults) Check(h Host) error {
	for k, f := range d.Folders {
		i := slices.IndexFunc(Folders, func(x Folder) bool { return x.Key == k })
		if i < 0 {
			return fmt.Errorf("no kind of folder %q", k)
		}
		if err := mediaFolder(Folders[i].Label, f, h); err != nil {
			return err
		}
	}
	for _, p := range []string{d.Data, d.Cache} {
		if p != "" && p != h.AppsDir && !slices.Contains(h.Places, p) {
			return fmt.Errorf("%s isn't a place for apps' files on this server (APPS_PLACES)", p)
		}
	}
	return nil
}

// Folder is the folder a media volume starts with: the owner's choice for
// its kind, else a suggestion inside the first media folder. have are the
// names known to be there, so "Music" is suggested rather than a new
// "music" beside it.
func (d Defaults) Folder(volume string, h Host, have []string) string {
	if f := d.Folders[volume]; f != "" && mediaFolder("", f, h) == nil {
		return f
	}
	if len(h.MediaRoots) == 0 {
		return ""
	}
	names := []string{volume}
	if i := slices.IndexFunc(Folders, func(x Folder) bool { return x.Key == volume }); i >= 0 {
		names = Folders[i].under
	}
	root := h.MediaRoots[0]
	if len(names) == 0 {
		return root
	}
	for _, n := range names {
		for _, x := range have {
			if strings.EqualFold(x, n) && hostPathRe.MatchString("/"+x) {
				return path.Join(root, x)
			}
		}
	}
	return path.Join(root, names[0])
}

// Fill adds the defaults an install left out: a folder for each media
// volume and a place for data and cache. What the owner chose stays.
func (d Defaults) Fill(a App, o Options, h Host, have []string) Options {
	media, places := map[string]string{}, map[string]string{}
	for _, v := range a.AllVolumes() {
		switch place := map[string]string{KindData: d.Data, KindCache: d.Cache}[v.Kind]; {
		case v.Kind == KindMedia:
			if f := d.Folder(v.Name, h, have); f != "" {
				media[v.Name] = f
			}
		case place != "" && place != h.AppsDir && slices.Contains(h.Places, place):
			places[v.Name] = place
		}
	}
	for k, v := range o.Media {
		media[k] = v
	}
	for k, v := range o.Places {
		places[k] = v
	}
	o.Media, o.Places = nilIfEmpty(media), nilIfEmpty(places)
	return o
}

func nilIfEmpty(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return m
}

// mediaFolder checks a folder the owner chose for media.
func mediaFolder(label, folder string, h Host) error {
	if !hostPathRe.MatchString(folder) || path.Clean(folder) != folder {
		return fmt.Errorf("%s: %q must be an absolute path without spaces or special characters", label, folder)
	}
	if MediaRoot(h, folder) == "" {
		return fmt.Errorf("%s: %s isn't inside the media folders (%s)", label, folder, strings.Join(h.MediaRoots, ", "))
	}
	return nil
}

// MediaRoot is the media folder that folder is in or is, or "".
func MediaRoot(h Host, folder string) string {
	best := ""
	for _, r := range h.MediaRoots {
		if (folder == r || strings.HasPrefix(folder, strings.TrimSuffix(r, "/")+"/")) && len(r) > len(best) {
			best = r
		}
	}
	return best
}
