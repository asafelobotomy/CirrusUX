package access

import "strings"

// HostKeys are the keys sshd shows a client, so a person can compare what
// a first connection asks about with what the server itself says. sshdT is
// `sshd -T`, whose hostkey lines name the private files; read reads the
// public one beside each.
func HostKeys(sshdT string, read func(path string) ([]byte, error)) []Key {
	var keys []Key
	for _, line := range strings.Split(sshdT, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(line), " ")
		if k != "hostkey" || v == "" || len(keys) >= 8 {
			continue
		}
		raw, err := read(v + ".pub")
		if err != nil || len(raw) > 16<<10 {
			continue
		}
		if key, err := ParseKey(string(raw)); err == nil && !key.Options {
			key.Comment = ""
			keys = append(keys, key)
		}
	}
	return keys
}
