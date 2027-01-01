package applink

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"regexp"
	"strings"
)

// Every app makes its API key itself and keeps it in its own settings file.
// It is read there each time it is needed; CirrusUX keeps no copy.

// KeyFiles are those files, inside each app's config volume.
var KeyFiles = map[string]string{
	"sonarr": "config.xml", "radarr": "config.xml", "lidarr": "config.xml", "prowlarr": "config.xml",
	"bazarr": "config/config.yaml", "seerr": "settings.json",
	"sabnzbd": "sabnzbd.ini", "qbittorrent": "qBittorrent/qBittorrent.conf",
}

// What a key may look like: nothing that could end a header or a line.
var keyRe = regexp.MustCompile(`^[A-Za-z0-9_+/=-]{16,200}$`)

// Key finds an app's API key in its settings file; "" if it has none.
func Key(id string, file []byte) string {
	k := ""
	switch id {
	case "sonarr", "radarr", "lidarr", "prowlarr":
		var c struct{ ApiKey string }
		_ = xml.Unmarshal(file, &c)
		k = c.ApiKey
	case "bazarr":
		k = setting(file, "auth:", "apikey", ":")
	case "sabnzbd":
		k = setting(file, "[misc]", "api_key", "=")
	case "qbittorrent":
		k = setting(file, "[WebUI]", "APIKey", "=")
	case "seerr":
		var c struct {
			Main struct {
				APIKey string `json:"apiKey"`
			} `json:"main"`
		}
		_ = json.Unmarshal(file, &c)
		k = c.Main.APIKey
	}
	if k = strings.TrimSpace(k); keyRe.MatchString(k) {
		return k
	}
	return ""
}

// setting is one value in a section of an INI file, or of a YAML file with
// sections and nothing deeper than what is asked for.
func setting(file []byte, section, name, sep string) string {
	sc := bufio.NewScanner(bytes.NewReader(file))
	sc.Buffer(nil, 1<<20)
	in := false
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), " \t\r")
		starts := strings.HasPrefix(l, "[") // [section]
		if sep == ":" {
			starts = l != "" && !strings.ContainsAny(l[:1], " \t#-")
		}
		if starts {
			in = l == section
			continue
		}
		if k, v, ok := strings.Cut(l, sep); in && ok && strings.TrimSpace(k) == name {
			return strings.Trim(strings.TrimSpace(v), `'"`)
		}
	}
	return ""
}
