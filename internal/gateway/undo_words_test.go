package gateway

import "testing"

func TestAnUndoIsWordedAsWhatToDo(t *testing.T) {
	s, _, _ := buildServer(t, testPipeline)
	for req, want := range map[*ActionReq]string{
		{Action: "git_pull_unmerge", Args: map[string]string{"name": "demo", "number": "3"}}:              "Undo the merge of pull request 3 of demo",
		{Action: "git_ref_restore", Args: map[string]string{"name": "demo", "ref": "refs/heads/fix/two"}}: "Restore fix/two in demo",
	} {
		if got := s.undoLabel(req); got != want {
			t.Errorf("%s: %q, want %q", req.Action, got, want)
		}
	}
}
