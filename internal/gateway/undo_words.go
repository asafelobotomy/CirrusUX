package gateway

import "strings"

// An action's label says what was done ("Restored fix/two in demo"). Beside
// "to undo:" the same words name something that hasn't happened, so they
// are turned into what to do ("Restore fix/two in demo").
var undoVerbs = map[string]string{
	"Restored": "Restore", "Undid": "Undo", "Deleted": "Delete", "Removed": "Remove",
	"Started": "Start", "Stopped": "Stop", "Restarted": "Restart", "Made": "Make",
	"Put": "Put", "Set": "Set", "Renamed": "Rename", "Opened": "Open", "Locked": "Lock",
	"Unlocked": "Unlock", "Kept": "Keep", "Created": "Create", "Changed": "Change",
	"Allowed": "Allow", "Added": "Add", "Updated": "Update", "Closed": "Close",
	"Reopened": "Reopen", "Moved": "Move", "Installed": "Install", "Turned": "Turn",
	"Switched": "Switch", "Published": "Publish", "Withdrew": "Withdraw",
}

// undoLabel words the action that undoes an entry.
func (s *Server) undoLabel(undo *ActionReq) string {
	label := s.label(actionSpecs[undo.Action], undo.Args)
	first, rest, _ := strings.Cut(label, " ")
	if verb, ok := undoVerbs[first]; ok {
		return verb + " " + rest
	}
	return label
}
