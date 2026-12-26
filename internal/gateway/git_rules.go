package gateway

import (
	"fmt"
	"strconv"
	"strings"

	"cirrusux/internal/githost"
)

// Push rules (docs/GIT.md): the arguments of git_push_rules, and the
// rules in words for Activity.

func rulesOf(a gitArgs) githost.PushRules {
	n, _ := strconv.Atoi(a["max_file"])
	return githost.PushRules{Secrets: a["secrets"] != "off", MaxFileMB: n, Blocked: githost.ParseBlocked(a["blocked"])}
}

func rulesWords(r githost.PushRules) string {
	parts := []string{"secrets are refused"}
	if !r.Secrets {
		parts[0] = "secrets aren't looked for"
	}
	if r.MaxFileMB > 0 {
		parts = append(parts, fmt.Sprintf("no file over %d MiB", r.MaxFileMB))
	}
	if len(r.Blocked) > 0 {
		parts = append(parts, "no files named "+strings.Join(r.Blocked, ", "))
	}
	return strings.Join(parts, "; ")
}
