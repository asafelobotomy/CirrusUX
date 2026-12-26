package access

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// What moved over SFTP and FTPS, read back from the journal. OpenSSH writes
// a line per file only when its sftp server is started with -l INFO;
// pure-ftpd always does.

// Transfer is one file that went to or from the server.
type Transfer struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	From string    `json:"from,omitempty"` // the other machine's address
	// Received: the server got it; otherwise it was sent out.
	Received bool   `json:"received"`
	Path     string `json:"path"`
	Bytes    int64  `json:"bytes"`
	Via      string `json:"via"` // SFTP or FTPS
	Failed   bool   `json:"failed,omitempty"`
}

// TransferTags are the journal identifiers that hold them.
var TransferTags = []string{"internal-sftp", "sftp-server", "pure-ftpd"}

var (
	sftpOpened = regexp.MustCompile(`^session opened for local user (\S+) from \[([^\]]+)\]`)
	sftpClose  = regexp.MustCompile(`^(?:forced )?close "(.*)" bytes read (\d+) written (\d+)$`)
	ftpMoved   = regexp.MustCompile(`^\(([^@()]*)@([^()]*)\) \[NOTICE\] (.*) (uploaded|downloaded)  ?\((\d+) bytes`)
)

type journalLine struct {
	At      string          `json:"__REALTIME_TIMESTAMP"`
	Tag     string          `json:"SYSLOG_IDENTIFIER"`
	PID     string          `json:"_PID"`
	Message json.RawMessage `json:"MESSAGE"`
}

// text is a journal message: a string, or bytes when it isn't plain text.
func (l journalLine) text() string {
	var s string
	if json.Unmarshal(l.Message, &s) == nil {
		return s
	}
	var ints []int
	if json.Unmarshal(l.Message, &ints) != nil {
		return ""
	}
	b := make([]byte, len(ints))
	for i, n := range ints {
		b[i] = byte(n)
	}
	return strings.ToValidUTF8(string(b), "�")
}

// ParseTransfers reads `journalctl -o json` lines, oldest first, and gives
// the newest max transfers, newest first.
func ParseTransfers(out string, max int) []Transfer {
	type session struct{ who, from string }
	open := map[string]session{}
	list := []Transfer{}
	for line := range strings.Lines(out) {
		var l journalLine
		if json.Unmarshal([]byte(line), &l) != nil {
			continue
		}
		us, err := strconv.ParseInt(l.At, 10, 64)
		if err != nil {
			continue
		}
		at, msg := time.UnixMicro(us).UTC(), l.text()
		if l.Tag == "pure-ftpd" {
			if m := ftpMoved.FindStringSubmatch(msg); m != nil {
				n, _ := strconv.ParseInt(m[5], 10, 64)
				list = append(list, Transfer{At: at, Who: m[1], From: m[2], Received: m[4] == "uploaded", Path: m[3], Bytes: n, Via: "FTPS"})
			}
			continue
		}
		if m := sftpOpened.FindStringSubmatch(msg); m != nil {
			open[l.PID] = session{m[1], m[2]}
			continue
		}
		m := sftpClose.FindStringSubmatch(msg)
		if m == nil {
			continue
		}
		read, _ := strconv.ParseInt(m[2], 10, 64)
		written, _ := strconv.ParseInt(m[3], 10, 64)
		if read == 0 && written == 0 {
			continue // opened and closed, nothing moved
		}
		s := open[l.PID]
		list = append(list, Transfer{At: at, Who: s.who, From: s.from, Received: written > 0, Path: m[1], Bytes: read + written,
			Via: "SFTP", Failed: strings.HasPrefix(msg, "forced ")})
	}
	if len(list) > max {
		list = list[len(list)-max:]
	}
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list
}
