package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"regexp"
	"time"
)

// Stopping a connected app's command. Ending ssh doesn't: sshd leaves the
// command going. So each command first says which process group it is
// (sshd gives every one its own), and stopping it is a second command that
// ends that group.

const (
	// stopWithin is how long the second command may take.
	stopWithin = 30 * time.Second
	groupMark  = "cirrusux-group:"
	// markWithin is how much may come before the mark, from a login
	// shell's own files.
	markWithin = 64 << 10
)

// startWords wraps a command: it names its group on a line of its own, and
// then is run by the account's shell as sshd would have. If nobody is
// there to read that line any more, the command isn't run. It is encoded
// because the words pass through that shell first, whichever it is.
func startWords(command string) string {
	return `exec /bin/sh -c 'echo "` + groupMark + `$$" >&2 || exit 1; exec "${SHELL:-/bin/sh}" -c "$(echo "$1" | base64 -d)"' sh ` +
		base64.StdEncoding.EncodeToString([]byte(command))
}

// stopWords ends a group: it is asked, then made to. What runs under sudo
// isn't the account's to end, but then sudo can end it too. Exit code 0
// means that nothing of it is left.
func stopWords(group string) string {
	return `exec /bin/sh -c 'left() { ps -A -o pgid= -o stat= | grep -v " Z" | grep -Eq "^ *$1 "; }
kill -TERM "-$1" 2>/dev/null
for i in 1 2 3; do left "$1" || exit 0; sleep 1; done
kill -KILL "-$1" 2>/dev/null
sleep 1
left "$1" || exit 0
sudo -n kill -KILL -- "-$1" 2>/dev/null
sleep 1
! left "$1"' sh ` + group
}

var groupLine = regexp.MustCompile(groupMark + `([1-9][0-9]*)\r?\n`)

// groupSeen passes on what a command prints, without the line that names
// its group.
type groupSeen struct {
	out   clipped
	early []byte
	group string
	past  bool
}

func (g *groupSeen) Write(p []byte) (int, error) {
	if g.past {
		return g.out.Write(p)
	}
	g.early = append(g.early, p...)
	if m := groupLine.FindSubmatchIndex(g.early); m != nil {
		g.group = string(g.early[m[2]:m[3]])
		g.early = append(bytes.Clone(g.early[:m[0]]), g.early[m[1]:]...)
		g.flush()
	} else if len(g.early) > markWithin {
		g.flush()
	}
	return len(p), nil
}

func (g *groupSeen) flush() {
	g.past = true
	_, _ = g.out.Write(g.early)
	g.early = nil
}

func (g *groupSeen) String() string {
	if !g.past {
		g.flush()
	}
	return g.out.String()
}

// endGroup stops a command on the server.
func (s *Server) endGroup(account, group string) error {
	if group == "" {
		return nil // it hadn't started, and now won't
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopWithin)
	defer cancel()
	if err := s.sshCommand(ctx, account, stopWords(group)).Run(); err != nil {
		return errors.New("the owner disconnected the app, but its command couldn't be stopped and may still be running")
	}
	return nil
}

// sshCommand is ssh about to run words as an account.
func (s *Server) sshCommand(ctx context.Context, account, words string) *exec.Cmd {
	argv := s.commandArgv(account, words)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir, cmd.WaitDelay = s.termDir(), 2*time.Second
	cmd.Env = []string{"LANG=C.UTF-8", "PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + s.termDir()}
	return cmd
}
