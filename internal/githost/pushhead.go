package githost

import (
	"bytes"
	"encoding/hex"
	"io"
	"strconv"
	"strings"
)

// What a push asks for, read from the start of its request: the branches
// and tags it would change, and the options sent with `git push -o`. The
// gateway reads it before git does, to decide whether this push may
// rewrite history and whether its builds are skipped.

// PushCommand is one change a push asks for. Old or New is all zeros for
// a ref the push creates or deletes.
type PushCommand struct{ Old, New, Ref string }

// Creates and Deletes tell which kind of change it is.
func (c PushCommand) Creates() bool { return strings.Trim(c.Old, "0") == "" }
func (c PushCommand) Deletes() bool { return strings.Trim(c.New, "0") == "" }

// PushHead is the list of changes and the push options. OK is false when
// the list couldn't be read as git would read it; the caller then treats
// the push as touching everything.
type PushHead struct {
	Commands []PushCommand
	Options  []string
	// Caps is what the client said it can do, such as report-status.
	Caps []string
	OK   bool
}

// HasOption reports whether the push was sent with `-o name`.
func (p PushHead) HasOption(name string) bool {
	for _, o := range p.Options {
		if o == name {
			return true
		}
	}
	return false
}

const (
	maxPushCommands = 10000
	maxPushOptions  = 32
)

// ReadPushHead reads the head of a receive-pack request from r, at most
// limit bytes of it, and returns it with every byte it took from r, so
// the caller can hand git the whole request.
func ReadPushHead(r io.Reader, limit int64) (PushHead, []byte) {
	var took bytes.Buffer
	head := parsePushHead(io.TeeReader(io.LimitReader(r, limit), &took))
	return head, took.Bytes()
}

func parsePushHead(r io.Reader) PushHead {
	var h PushHead
	caps, first := "", true
	for {
		line, flush, ok := readPkt(r)
		if !ok {
			return PushHead{}
		}
		if flush {
			break
		}
		s := strings.TrimSuffix(string(line), "\n")
		if strings.HasPrefix(s, "shallow ") {
			continue
		}
		if first {
			// The first change carries what the client can do after a NUL.
			s, caps, _ = strings.Cut(s, "\x00")
			first = false
		}
		f := strings.SplitN(s, " ", 3)
		// Anything else (a signed push's certificate, a name git would
		// read differently) isn't guessed at.
		if len(f) != 3 || !isObjectID(f[0]) || len(f[1]) != len(f[0]) || !isObjectID(f[1]) ||
			f[2] == "" || strings.ContainsAny(f[2], "\x00\n ") || len(h.Commands) == maxPushCommands {
			return PushHead{}
		}
		h.Commands = append(h.Commands, PushCommand{Old: f[0], New: f[1], Ref: f[2]})
	}
	h.Caps = strings.Fields(caps)
	if h.Can("push-options") && len(h.Commands) > 0 {
		for {
			line, flush, ok := readPkt(r)
			if !ok || len(h.Options) == maxPushOptions && !flush {
				return PushHead{}
			}
			if flush {
				break
			}
			h.Options = append(h.Options, strings.TrimSuffix(string(line), "\n"))
		}
	}
	h.OK = true
	return h
}

// readPkt reads one pkt-line: its payload, or flush for the line that
// ends a section.
func readPkt(r io.Reader) (payload []byte, flush, ok bool) {
	var size [4]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, false, false
	}
	n, err := strconv.ParseUint(string(size[:]), 16, 16)
	if err != nil {
		return nil, false, false
	}
	if n == 0 {
		return nil, true, true
	}
	if n <= 4 { // delimiters belong to protocol 2, which pushes don't use
		return nil, false, false
	}
	payload = make([]byte, n-4)
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, false, false
	}
	return payload, false, true
}

func isObjectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Can reports whether the client named a capability.
func (p PushHead) Can(name string) bool {
	for _, c := range p.Caps {
		if c == name {
			return true
		}
	}
	return false
}
