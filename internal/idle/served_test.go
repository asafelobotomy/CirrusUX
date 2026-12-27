package idle

import (
	"os"
	"path/filepath"
	"testing"
)

// With Docker, someone using an app over its tailnet address is a
// connection from 127.0.0.1 to docker-proxy. It counts, and no other does.
func TestServedConnectionsCount(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.json"), []byte(`{"app":"app","mainPort":8086,"options":{"tailnet":8443}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "other.json"), []byte(`{"app":"other","mainPort":8090,"options":{}}`), 0o644)
	conns := ParseSS("0 0 127.0.0.1:8086 127.0.0.1:41000\n0 0 127.0.0.1:8090 127.0.0.1:41001\n0 0 127.0.0.1:41000 127.0.0.1:8086",
		"LISTEN 0 4096 127.0.0.1:8086 0.0.0.0:*\nLISTEN 0 4096 0.0.0.0:8090 0.0.0.0:*")
	cfg := DefaultConfig()
	if r := ConnReason(append(Counted(conns, cfg), ServedConns(conns, ServedPorts(dir), cfg)...)); r != "host conns: 8086<-127.0.0.1" {
		t.Errorf("reason %q", r)
	}
}
