package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Two webhooks on one host are told apart by the names they were given,
// and a receiver that is slow to answer isn't said to be out of reach:
// it may well have got the message.
func TestWebhookNamesAndSlowAnswers(t *testing.T) {
	p := newPushRepo(t)
	release := make(chan struct{})
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-release
		}
	}))
	defer there.Close()
	defer close(release)
	p.s.webhooks.client.Timeout = 200 * time.Millisecond

	const at = "/api/git/repos/notes/webhooks"
	if w := do(p.h, "POST", at, `{"url":"`+there.URL+`/hook","name":"`+strings.Repeat("n", 41)+`"}`, actor); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "CG-541") {
		t.Errorf("a name too long: %d %s", w.Code, w.Body)
	}
	do(p.h, "POST", at, `{"url":"`+there.URL+`/hook","name":" Chat room "}`, actor)
	w := do(p.h, "POST", at, `{"url":"`+there.URL+`/slow"}`, actor)
	var view struct{ List []WebhookView }
	json.Unmarshal(w.Body.Bytes(), &view)
	if w.Code != http.StatusOK || len(view.List) != 2 || view.List[0].Name != "Chat room" || view.List[1].Name != "" || view.List[0].Host != view.List[1].Host {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if got := lastAuditWith(p.s, "Chat room"); got != `Added a webhook to notes, to `+view.List[0].Host+` ("Chat room")` {
		t.Errorf("audit: %q", got)
	}
	if w := do(p.h, "POST", at+"/"+view.List[0].ID+"/test", "", actor); w.Code != http.StatusOK {
		t.Errorf("test of the quick one: %d %s", w.Code, w.Body)
	}
	w = do(p.h, "POST", at+"/"+view.List[1].ID+"/test", "", actor)
	if !strings.Contains(w.Body.String(), "didn't answer within") || !strings.Contains(w.Body.String(), "CG-542") || strings.Contains(w.Body.String(), "couldn't be reached") {
		t.Errorf("test of the slow one: %d %s", w.Code, w.Body)
	}
	// A dead address is still said to be out of reach.
	there2 := httptest.NewServer(http.NotFoundHandler())
	dead := there2.URL
	there2.Close()
	p.s.webhooks.remove("notes", view.List[0].ID)
	w = do(p.h, "POST", at, `{"url":"`+dead+`/x"}`, actor)
	json.Unmarshal(w.Body.Bytes(), &view)
	if w := do(p.h, "POST", at+"/"+view.List[len(view.List)-1].ID+"/test", "", actor); !strings.Contains(w.Body.String(), "couldn't be reached") {
		t.Errorf("a dead address: %d %s", w.Code, w.Body)
	}
}
