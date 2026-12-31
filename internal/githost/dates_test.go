package githost

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// A commit can carry a date JSON can't hold (GitLab's test repository has
// one in the year 292278994). It must not empty the list of repositories.
func TestCommitDatesJSONCantHold(t *testing.T) {
	h := newHost(t)
	for i, date := range []string{"9223372036854775", "-99999999999999"} {
		name := fmt.Sprintf("odd%d", i)
		mustCreate(t, h, name)
		commitOn(t, h, name, "main", map[string]string{"a": "a"}, "start")
		tree := gitIn(t, h.path(name), "rev-parse", "main^{tree}")
		cmd := exec.Command("git", "hash-object", "-t", "commit", "-w", "--stdin", "--literally")
		cmd.Dir = h.path(name)
		cmd.Stdin = strings.NewReader("tree " + tree + "\nauthor T <t@example.com> " + date + " +0000\ncommitter T <t@example.com> " + date + " +0000\n\nodd\n")
		id, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		gitIn(t, h.path(name), "update-ref", "refs/heads/main", strings.TrimSpace(string(id)))
		info, err := h.Info(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := json.Marshal(info); err != nil {
			t.Errorf("a repository with a commit dated %s: %v", date, err)
		}
	}
	list, err := h.List(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("list: %v, %v", list, err)
	}
	if _, err := json.Marshal(list); err != nil {
		t.Errorf("the list: %v", err)
	}
}
