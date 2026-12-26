package githost

import "testing"

func TestCheckRemoteURL(t *testing.T) {
	for _, good := range []string{"https://github.com/me/notes", "https://example.com/me/notes", "https://git.example.org:3000/me/notes.git", "https://codeberg.org/me/group/notes"} {
		if err := CheckRemoteURL(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{"http://github.com/me/notes", "https://github.com/me", "http://example.com/me/notes", "https://github.com/me/notes/x", "https://token@github.com/me/notes",
		"https://me:pw@example.com/me/notes", "https://example.com/", "https://example.com/a/../b", "https://example.com/a?x=1", "https://example.com/a#b", "ssh://example.com/a",
		"https://example.com/a//b", "https://example.com/-x", "https://GitHub.com/me/notes", "https://example.com/a b", "https://example.com/a'b"} {
		if err := CheckRemoteURL(bad); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	if Place("https://github.com/me/notes") != "GitHub" || Place("https://git.example.org:3000/me/notes") != "git.example.org:3000" {
		t.Error("Place")
	}
	if !SameHost("https://a.example/x", "https://A.example/y") || SameHost("https://a.example/x", "https://b.example/x") || SameHost("", "") {
		t.Error("SameHost")
	}
}
