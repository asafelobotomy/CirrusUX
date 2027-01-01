package applink

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
)

// Seerr takes Sonarr and Radarr over its API only once somebody has signed
// in to it, which is the owner's to do. So its link is written in its
// settings file, while it is stopped.

// SeerrSettings is Seerr's settings file with its link to target made or
// refreshed, or old itself when nothing changes.
func SeerrSettings(old []byte, target App, lib Library, again bool) ([]byte, error) {
	return seerr(old, target.ID, func(servers []any) ([]any, bool) {
		for _, s := range servers {
			if m, ok := s.(map[string]any); ok && m["hostname"] == target.ID {
				same := m["apiKey"] == target.Key && m["port"] == json.Number(strconv.Itoa(target.Port))
				m["apiKey"], m["port"] = target.Key, target.Port
				return servers, !same
			}
		}
		if again {
			return servers, false
		}
		return append(servers, seerrServer(servers, target, lib)), true
	})
}

// SeerrWithout is the file without the link to target.
func SeerrWithout(old []byte, target string) ([]byte, error) {
	return seerr(old, target, func(servers []any) ([]any, bool) {
		kept := []any{}
		for _, s := range servers {
			if m, ok := s.(map[string]any); !ok || m["hostname"] != target {
				kept = append(kept, s)
			}
		}
		return kept, len(kept) != len(servers)
	})
}

func seerr(old []byte, list string, change func([]any) ([]any, bool)) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(old))
	dec.UseNumber() // every number goes back as it was
	var all map[string]any
	if err := dec.Decode(&all); err != nil || all == nil {
		return nil, errors.New("Seerr's settings file can't be read")
	}
	servers, _ := all[list].([]any)
	now, changed := change(servers)
	if !changed {
		return old, nil
	}
	all[list] = now
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	err := enc.Encode(all)
	return b.Bytes(), err
}

func seerrServer(servers []any, target App, lib Library) map[string]any {
	next, first := int64(0), true
	for _, s := range servers {
		m, _ := s.(map[string]any)
		if n, ok := m["id"].(json.Number); ok {
			if i, err := n.Int64(); err == nil && i >= next {
				next = i + 1
			}
		}
		if m["isDefault"] == true && m["is4k"] != true {
			first = false // the owner has one they use
		}
	}
	s := map[string]any{
		"id": next, "name": target.Name, "hostname": target.ID, "port": target.Port, "apiKey": target.Key,
		"useSsl": false, "baseUrl": "", "is4k": false, "isDefault": first, "syncEnabled": true, "preventSearch": false,
		"activeProfileId": lib.ProfileID, "activeProfileName": lib.ProfileName, "activeDirectory": lib.Folder,
		"tags": []any{}, "tagRequests": false, "overrideRule": []any{},
	}
	if target.ID == "radarr" {
		s["minimumAvailability"] = "released"
	} else {
		s["seriesType"], s["animeSeriesType"], s["animeTags"] = "standard", "anime", []any{}
		s["enableSeasonFolders"], s["monitorNewItems"] = true, "all"
	}
	return s
}
