package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"cirrusux/internal/helperapi"
)

// An upload the browser stops is written down as stopped, not as a failure
// of the server's.
func TestUploadStoppedByTheBrowser(t *testing.T) {
	s, srv := filesServer(t, helperapi.ModFiles)
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		// Half of it is sent, and then no more.
		req, _ := http.NewRequestWithContext(ctx, "PUT", srv.URL+"/api/files/upload?path=/srv/media/big.bin", io.MultiReader(bytes.NewReader(make([]byte, 500)), stalled{ctx}))
		req.ContentLength = 1000
		for k, v := range actor {
			req.Header.Set(k, v)
		}
		if resp, err := srv.Client().Do(req); err == nil {
			resp.Body.Close()
		}
	}()
	c := agentSide(t, srv)
	go func() {
		resp := agentDo(t, srv, "GET", "/agent/files/"+c.ID, nil)
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}()
	time.Sleep(100 * time.Millisecond)
	stop()
	<-done
	var past []PanelTransfer
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && len(past) == 0; time.Sleep(10 * time.Millisecond) {
		s.files.mu.Lock()
		past = append(past, s.files.past...)
		s.files.mu.Unlock()
	}
	if len(past) != 1 || !past[0].Stopped || !past[0].Failed || past[0].Bytes != 0 || past[0].Error != stoppedMsg {
		t.Fatalf("history: %+v", past)
	}
	if e := s.store.RecentAudit(1)[0]; e.What != "Uploaded /srv/media/big.bin (stopped)" || e.Result != stoppedMsg || e.UndoAction != nil {
		t.Errorf("activity: %+v", e)
	}
}

// stalled is a body that sends nothing more until its request is stopped.
type stalled struct{ ctx context.Context }

func (s stalled) Read([]byte) (int, error) {
	<-s.ctx.Done()
	return 0, s.ctx.Err()
}
