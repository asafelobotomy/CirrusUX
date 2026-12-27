package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"io"
	"net"
	"os"
	"testing"
)

func TestAgentSignsWithItsKeyOnly(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	socket, done, err := Agent(key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ask := func(kind byte, parts ...[]byte) []byte {
		t.Helper()
		var m, f bytes.Buffer
		m.WriteByte(kind)
		for _, p := range parts {
			putString(&m, p)
		}
		putString(&f, m.Bytes())
		if _, err := c.Write(f.Bytes()); err != nil {
			t.Fatal(err)
		}
		var n uint32
		if err := binary.Read(c, binary.BigEndian, &n); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, n)
		if _, err := io.ReadFull(c, got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := ask(agentList); got[0] != agentListAnswer || !bytes.Contains(got, keyBlob(pub)) {
		t.Errorf("list: %x", got)
	}
	got := ask(agentSign, keyBlob(pub), []byte("hello"))
	if got[0] != agentSignAnswer || !ed25519.Verify(pub, []byte("hello"), got[len(got)-ed25519.SignatureSize:]) {
		t.Errorf("sign: %x", got)
	}
	if got := ask(agentSign, keyBlob(other), []byte("hello")); got[0] != agentFailure {
		t.Errorf("another key: %x", got)
	}
	if got := ask(17); got[0] != agentFailure { // add a key
		t.Errorf("another question: %x", got)
	}
	done()
	if _, err := os.Stat(socket); err == nil {
		t.Error("the socket is still there")
	}
}
