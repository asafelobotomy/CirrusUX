package access

import (
	"io/fs"
	"testing"
)

func TestHostKeys(t *testing.T) {
	files := map[string]string{
		"/etc/ssh/ssh_host_ed25519_key.pub": edKey(7, "root@homeserver") + "\n",
		"/etc/ssh/ssh_host_rsa_key.pub":     "not a key\n",
	}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, fs.ErrNotExist // never the private file
	}
	got := HostKeys("port 22\nhostkey /etc/ssh/ssh_host_rsa_key\nhostkey /etc/ssh/ssh_host_ecdsa_key\nhostkey /etc/ssh/ssh_host_ed25519_key\n", read)
	want, _ := ParseKey(edKey(7, ""))
	if len(got) != 1 || got[0].Type != "ssh-ed25519" || got[0].Fingerprint != want.Fingerprint || got[0].Comment != "" {
		t.Errorf("got %+v", got)
	}
	if !FingerprintRe.MatchString(got[0].Fingerprint) {
		t.Errorf("fingerprint %q", got[0].Fingerprint)
	}
	if keys := HostKeys("", read); keys != nil {
		t.Errorf("no sshd -T: %+v", keys)
	}
}
