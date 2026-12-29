package offsite

import (
	"errors"
	"fmt"
	"strings"
)

// rclone and ssh say why a copy failed in their own words: "ssh: handshake
// failed: … no supported methods remain". The panel shows what that means
// and what to do; the tool's own line stays in the copy's journal.

// plain is a failed copy in words for the Backups page. A failure it
// doesn't know stays as the tool said it.
func plain(msg string, s Settings) string {
	low := strings.ToLower(msg)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	if s.Kind == S3 {
		switch {
		case has("no such host"):
			return "The endpoint's name can't be found. Check the endpoint's address."
		case has("connection refused", "i/o timeout", "no route to host", "network is unreachable", "context deadline exceeded"):
			return "The endpoint doesn't answer. Check its address, and that the server can reach the internet."
		case has("invalidaccesskeyid", "signaturedoesnotmatch", "accessdenied", "access denied", "status code: 403", "forbidden"):
			return "The bucket refused the access key. Check the access key ID, the secret access key and what the key may do in this bucket."
		case has("nosuchbucket"):
			return "There is no bucket called " + s.Bucket + " there. Check the bucket's name and the region."
		}
		return msg
	}
	account := fmt.Sprintf("%s on %s", s.User, s.Host)
	switch {
	case has("no such host"):
		return "The name " + s.Host + " can't be found. Check the address."
	case has("connection refused"):
		return fmt.Sprintf("%s refuses connections on port %d. Check the port, and that SSH or SFTP is on there.", s.Host, s.Port)
	case has("key mismatch", "host key verification failed", "knownhosts"):
		return s.Host + " shows another key than when the copy was set up. If that machine was set up anew, save the copy's settings again. If not, something may be in between."
	// Before "it doesn't answer": a machine that drops the connection while
	// signing in has answered.
	case has("unable to authenticate", "no supported methods remain", "handshake failed", "permission denied (publickey"):
		return "Couldn't log in as " + account + ". Most likely the key below isn't in that account's authorized_keys yet, or the account's name is wrong."
	case has("i/o timeout", "no route to host", "network is unreachable", "connection timed out", "context deadline exceeded"):
		return s.Host + " doesn't answer. Check the address, and that the machine is on and the server can reach it."
	case has("permission denied"):
		return "The account " + account + " may not write to " + s.Folder + ". Check the folder and who owns it."
	case has("no space left", "quota exceeded", "disk quota"):
		return s.Host + " is full. Make room there, or keep fewer copies."
	}
	return msg
}

// recorded is a failed copy that is in the record the panel shows.
type recorded struct{ error }

// Recorded says whether a failed Copy left its reason for the panel. The
// copy's unit then needn't count as failed as well.
func Recorded(err error) bool {
	var r recorded
	return errors.As(err, &r)
}
