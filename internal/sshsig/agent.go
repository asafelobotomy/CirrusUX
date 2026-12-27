package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// The messages of the ssh-agent protocol that signing takes
// (draft-ietf-sshm-ssh-agent).
const (
	agentFailure     = 5
	agentList        = 11
	agentListAnswer  = 12
	agentSign        = 13
	agentSignAnswer  = 14
	maxAgentMessage  = 256 << 10
	agentIdleTimeout = 10 * time.Minute
)

// Agent answers one ssh that signs in with key, so that the key stays in
// memory and is never in a file for ssh to read. socket is where, for
// ssh's IdentityAgent, in a folder only this user can open; close ends it.
func Agent(key ed25519.PrivateKey) (socket string, close func(), err error) {
	// The system's own folder for this: a socket's path is short at most.
	dir, err := os.MkdirTemp("", "cirrusux-agent-*")
	if err != nil {
		return "", nil, err
	}
	socket = filepath.Join(dir, "s")
	l, err := net.Listen("unix", socket)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(agentIdleTimeout))
				for answerAgent(c, key) == nil {
				}
			}()
		}
	}()
	return socket, func() { _ = l.Close(); _ = os.RemoveAll(dir) }, nil
}

// answerAgent reads one question and answers it. It lists the key and
// signs with it, and refuses anything else.
func answerAgent(c io.ReadWriter, key ed25519.PrivateKey) error {
	var n uint32
	if err := binary.Read(c, binary.BigEndian, &n); err != nil {
		return err
	}
	if n == 0 || n > maxAgentMessage {
		return io.ErrUnexpectedEOF
	}
	msg := make([]byte, n)
	if _, err := io.ReadFull(c, msg); err != nil {
		return err
	}
	blob := keyBlob(key.Public().(ed25519.PublicKey))
	var out bytes.Buffer
	switch msg[0] {
	case agentList:
		out.WriteByte(agentListAnswer)
		_ = binary.Write(&out, binary.BigEndian, uint32(1))
		putString(&out, blob)
		putString(&out, nil)
	case agentSign:
		which, rest, ok := cutString(msg[1:])
		data, _, ok2 := cutString(rest)
		if !ok || !ok2 || !bytes.Equal(which, blob) {
			out.WriteByte(agentFailure)
			break
		}
		var sig bytes.Buffer
		putString(&sig, []byte(keyType))
		putString(&sig, ed25519.Sign(key, data))
		out.WriteByte(agentSignAnswer)
		putString(&out, sig.Bytes())
	default:
		out.WriteByte(agentFailure)
	}
	var framed bytes.Buffer
	putString(&framed, out.Bytes())
	_, err := c.Write(framed.Bytes())
	return err
}

// cutString takes one length-prefixed string off b.
func cutString(b []byte) (s, rest []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(b)
	if uint64(n) > uint64(len(b)-4) {
		return nil, nil, false
	}
	return b[4 : 4+n], b[4+n:], true
}
