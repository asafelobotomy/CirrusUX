package offsite

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPlainSaysTheLikelyCause(t *testing.T) {
	s := sftpSettings()
	for raw, want := range map[string]string{
		`Failed to create file system for "copy:copies": NewFs: couldn't connect SSH: ssh: handshake failed: read tcp 192.0.2.7:55654->192.0.2.9:22: read: connection reset by peer`: "authorized_keys",
		`couldn't connect SSH: ssh: handshake failed: ssh: unable to authenticate, attempted methods [none publickey], no supported methods remain`:                                  "Couldn't log in as copy on nas.example.net",
		`couldn't connect SSH: dial tcp 192.0.2.9:22: connect: connection refused`:                                                                                                   "refuses connections on port 22",
		`couldn't connect SSH: dial tcp: lookup nas.example.net: no such host`:                                                                                                       "can't be found",
		`couldn't connect SSH: dial tcp 192.0.2.9:22: i/o timeout`:                                                                                                                   "doesn't answer",
		`couldn't connect SSH: ssh: handshake failed: knownhosts: key mismatch`:                                                                                                      "another key",
		`mkdir failed: sftp: "Permission denied" (SSH_FX_PERMISSION_DENIED)`:                                                                                                         "may not write to backups/home",
	} {
		got := plain("reaching backups/home on nas.example.net: "+raw, s)
		if !strings.Contains(got, want) || strings.Contains(got, "NewFs") || strings.Contains(got, "ssh:") {
			t.Errorf("%s\n  became %q, want %q in it", raw, got, want)
		}
	}
	if got := plain("reading b on s3.example.com: SignatureDoesNotMatch: The request signature we calculated does not match", s3Settings()); !strings.Contains(got, "refused the access key") {
		t.Errorf("got %q", got)
	}
	// What it doesn't know is passed on as it was said.
	if got := plain("x didn't arrive whole", s); got != "x didn't arrive whole" {
		t.Errorf("got %q", got)
	}
}

func TestAFailedCopyIsRecordedInPlainWords(t *testing.T) {
	st, f, dir := setUp(t, sftpSettings())
	put(t, dir, day("21"))
	f.refuse = "mkdir"
	err := st.Copy(context.Background(), dir, "homeserver-system-", func(string) {})
	if err == nil || !Recorded(err) || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("the unit's own line should keep the tool's words: %v", err)
	}
	if l := st.Status(context.Background()).Last; l == nil || l.OK || !strings.Contains(l.Error, "may not write to backups/home") {
		t.Errorf("last = %+v", l)
	}
	if Recorded(errors.New("x")) || Recorded(nil) {
		t.Error("any error counts as recorded")
	}
}
