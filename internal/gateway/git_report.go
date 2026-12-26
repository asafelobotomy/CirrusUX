package gateway

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"cirrusux/internal/githost"
)

// The answer to a push, read on its way to the client. git says there
// which branches and tags it refused and why; for those that are refused
// the gateway adds the code and what to do, in lines git prints as
// "remote: ...". git's own words pass through unchanged.

// The bands of git's side channel: the first byte of each packet.
const (
	bandReport byte = 1 // the report the client reads
	bandText   byte = 2 // text the client prints
	bandFatal  byte = 3 // text the client prints, and stops
)

// maxReport bounds what is kept of each band; the rest still passes.
const maxReport = 1 << 20

// pushReport is what the answer said was refused, by full ref name.
type pushReport struct {
	refused map[string]githost.Code
	// more is asked, once git has answered, for lines to show the person
	// who pushed. Only set for a client that reads such lines.
	more func(refused map[string]githost.Code) []string
}

// list is each code once, in order.
func (p *pushReport) list() []githost.Code {
	var out []githost.Code
	for _, c := range p.refused {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out
}

// copy passes the answer from r to w, and before the packet that ends it
// adds what note says about the refusals, if there are any. An answer it
// can't follow is passed on as it is.
func (p *pushReport) copy(w http.ResponseWriter, r *bufio.Reader, note func([]githost.Code) []string) {
	var report, text bytes.Buffer
	rc := http.NewResponseController(w)
	for {
		size, err := r.Peek(4)
		if err != nil {
			break
		}
		n, err := strconv.ParseUint(string(size), 16, 16)
		if err != nil || n > 0 && n < 5 {
			break
		}
		if n == 0 {
			p.refused = refusals(report.Bytes(), text.String())
			if codes := p.list(); len(codes) > 0 {
				for _, line := range note(codes) {
					_, _ = io.WriteString(w, pktLine(string(bandText)+line+"\n"))
				}
			}
			if p.more != nil {
				for _, line := range p.more(p.refused) {
					_, _ = io.WriteString(w, pktLine(string(bandText)+line+"\n"))
				}
			}
			break
		}
		pkt := make([]byte, n)
		got, err := io.ReadFull(r, pkt)
		if _, werr := w.Write(pkt[:got]); werr != nil || err != nil {
			return
		}
		_ = rc.Flush()
		switch keep := pkt[5:]; pkt[4] {
		case bandReport:
			report.Write(keep[:min(len(keep), maxReport-report.Len())])
		case bandText:
			text.Write(keep[:min(len(keep), maxReport-text.Len())])
		}
	}
	_, _ = io.Copy(w, r)
	_ = rc.Flush()
}

// refusals reads git's report: "unpack ok", or why nothing was kept, then
// "ok <ref>" or "ng <ref> <why>" for each branch and tag.
func refusals(report []byte, text string) map[string]githost.Code {
	out := map[string]githost.Code{}
	whole := githost.CodePushRefused
	for len(report) >= 4 {
		n, err := strconv.ParseUint(string(report[:4]), 16, 16)
		if err != nil || n < 4 || int(n) > len(report) {
			break
		}
		line := strings.TrimSpace(string(report[4:n]))
		report = report[n:]
		if why, ok := strings.CutPrefix(line, "unpack "); ok && why != "ok" {
			whole = unpackCode(why + "\n" + text)
		}
		if rest, ok := strings.CutPrefix(line, "ng "); ok {
			ref, why, _ := strings.Cut(rest, " ")
			if out[ref] = refuseCode(why); strings.Contains(why, "unpacker error") {
				out[ref] = whole
			} else if strings.Contains(why, "pre-receive hook declined") {
				out[ref] = hookCode(text)
			}
		}
	}
	return out
}

// hookCode is the code the push rules' hook printed when it refused
// (githost/prereceive.go).
func hookCode(text string) githost.Code {
	for _, c := range []githost.Code{githost.CodePushSecret, githost.CodePushFileSize, githost.CodePushBlocked} {
		if strings.Contains(text, "CirrusUX refused this push ("+string(c)+")") {
			return c
		}
	}
	return githost.CodePushRefused
}

// unpackCode says why git kept nothing of a push, from what it printed.
func unpackCode(text string) githost.Code {
	switch {
	case strings.Contains(text, "exceeds maximum allowed size"):
		return githost.CodePushTooLarge
	case strings.Contains(text, "fsck error"), strings.Contains(text, "missing"), strings.Contains(text, "did not receive expected object"),
		strings.Contains(text, "invalid"), strings.Contains(text, "corrupt"), strings.Contains(text, "unresolved delta"):
		return githost.CodeBadObjects
	}
	return githost.CodePushRefused
}

// refuseCode says why git refused one branch or tag, from its reason.
func refuseCode(why string) githost.Code {
	switch {
	case strings.Contains(why, "non-fast-forward"):
		return githost.CodeRewrite
	case strings.Contains(why, "deletion of the current branch"):
		return githost.CodeDeleteDefault
	case strings.Contains(why, "missing necessary objects"), strings.Contains(why, "bad pack"):
		return githost.CodeBadObjects
	case strings.Contains(why, "funny refname"):
		return githost.CodePushName
	case strings.Contains(why, "failed to update"), strings.Contains(why, "lock"), strings.Contains(why, "but expected"),
		strings.Contains(why, "already exists"), strings.Contains(why, "cannot create"), strings.Contains(why, "refname conflict"): // git 2.98
		return githost.CodeRefUpdate
	}
	return githost.CodePushRefused
}

// refusalNote is what a person reads in their terminal about each code.
func (s *Server) refusalNote(r *http.Request) func([]githost.Code) []string {
	return func(codes []githost.Code) []string {
		var out []string
		for _, c := range codes {
			i := c.Info()
			out = append(out, "", "CirrusUX "+string(c)+": "+i.Title+".", i.Fix, "More: "+s.codeHelpURL(r, c))
		}
		return append(out, "")
	}
}
