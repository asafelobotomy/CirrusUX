package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func newModel(t *testing.T) string {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/v1/models":
			_, _ = io.WriteString(w, `{"data":[{"id":"small"},{"id":"big"}]}`)
		case r.URL.Path != "/v1/chat/completions":
			http.NotFound(w, r)
		case strings.Contains(string(b), "break it"):
			http.Error(w, "no", http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello \\u001b[2J\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"there.\"}}]}\n\ndata: [DONE]\n\n")
		}
	}))
	t.Cleanup(s.Close)
	return s.URL + "/v1"
}

func TestModelsAndAsk(t *testing.T) {
	r := newRig(t)
	r.login()
	r.report()
	at := newModel(t)
	r.want(r.run("", "ask", "Hi"), exitFailed, "", "")
	r.want(r.run("", "models", "add", "nonsense", at, "-y"), exitUsage, "", "ollama")
	r.want(r.run("", "models", "add", "compatible", at, "--model", "huge", "-y"), exitFailed, "", `no model "huge"`)
	r.want(r.run("", "models", "add", "compatible", at), exitUsage, "", "needs --yes")
	r.want(r.run("", "models", "add", "compatible", at, "--name", "Near", "--mine", "-y"), 0, "", "Done.")
	r.want(r.run("sekrit-key", "--no-input", "models", "add", "compatible", at, "--key", "--name", "Far", "--model", "big", "-y"), 0, "", "Done.")
	got := r.run("", "models", "--json")
	r.want(got, 0, `"Near"`, "")
	if strings.Contains(got.out, "sekrit") {
		t.Errorf("a key came back: %s", got.out)
	}
	r.want(r.run("", "models", "use", "big", "-y"), exitUsage, "", "--from")
	r.want(r.run("", "models", "use", "big", "--from", "near", "-y"), 0, "", "Done.")
	r.want(r.run("", "models"), 0, "usual", "")
	r.want(r.run("", "models", "test", "Near"), 0, "answers", "")
	r.want(r.run("", "models", "download", "small", "--from", "Near", "-y"), exitFailed, "", "only an Ollama server")

	got = r.run("", "ask", "Hi", "there")
	r.want(got, 0, "Hello [2Jthere.\n", "")
	r.want(r.run("", "ask", "And?", "--chat", "last", "--model", "small", "--json"), 0, `"answer"`, "")
	r.want(r.run("From a pipe", "--no-input", "ask", "-"), 0, "there.", "")
	r.want(r.run("", "ask", "break it"), exitFailed, "", "could not answer")
	r.want(r.run("", "ask", "Hi", "--model", "nothing"), exitUsage, "", "no model")
	r.want(r.run("", "ask"), exitUsage, "", "use it as")

	var id string
	for line := range strings.Lines(r.run("", "chats").out) {
		if strings.Contains(line, "Hi there") {
			id = strings.Fields(line)[0]
		}
	}
	r.want(r.run("", "chats", "show", id), 0, "And?", "")
	r.want(r.run("", "chats", "delete", id, "-y"), exitUsage, "", "--confirm")
	r.want(r.run("", "chats", "delete", id, "--confirm", id), 0, "", "Done.")
	r.want(r.run("", "chats", "show", id), exitFailed, "", "")
	r.want(r.run("", "models", "remove", "Near", "-y"), 0, "", "Done.")
	r.want(r.run("", "models", "remove", "Near", "-y"), exitUsage, "", "no model connection")
}

func TestCompletion(t *testing.T) {
	r := &rig{t: t, dir: t.TempDir()}
	for line, want := range map[string]string{
		"sto": "store\n", "store in": "install\n", "help sto": "store\n", "--server x store in": "install\n", "store install ": "", "store --wa": "--wait\n",
		"store --server ": "", "nonsense x": "", "--ye": "--yes\n",
	} {
		if got := r.run("", append([]string{"complete"}, strings.Split(line, " ")...)...); got.code != 0 || got.out != want {
			t.Errorf("%q: %d %q %q", line, got.code, got.out, got.err)
		}
	}
	r.want(r.run("", "completion"), exitUsage, "", "use it as")
	for name := range shells {
		script := r.run("", "completion", name).out
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		c := exec.Command(name, "-n")
		c.Stdin = strings.NewReader(script)
		if out, err := c.CombinedOutput(); err != nil {
			t.Errorf("%s: %v %s", name, err, out)
		}
	}
	for _, c := range commands {
		for _, w := range strings.Fields(c.does) {
			if !strings.Contains(c.args, w) {
				t.Errorf("%s: %q isn't in its help", c.name, w)
			}
		}
	}
}
