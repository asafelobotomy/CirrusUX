package gateway

// Which of the panel's routes the command line tool may use (cli.go).

const (
	cliNever = iota // only the panel: who signs in, and with what
	cliLook         // any key
	cliFull         // a key that may do anything
)

// cliNeeds says what each of the panel's routes asks of a command line
// key. One without a line is refused, and a test asks for every route to
// have one. A key that only looks doesn't get what can hold a password or
// is private: logs, files and their names, code, conversations, the
// terminal, and which access tokens there are (lookWords).
var cliNeeds = func() map[string]int {
	m := map[string]int{}
	add := func(need int, patterns ...string) {
		for _, p := range patterns {
			m[p] = need
		}
	}
	add(cliNever,
		"GET /api/vault", "POST /api/vault/apps/{app}/show",
		"GET /api/cli", "POST /api/cli/keys", "PUT /api/cli/keys/{id}", "DELETE /api/cli/keys/{id}",
		"GET /api/mcp", "PUT /api/mcp", "POST /api/mcp/check", "POST /api/mcp/apps", "PUT /api/mcp/apps/{id}", "DELETE /api/mcp/apps/{id}",
		"GET /api/people", "POST /api/people", "PUT /api/people/{id}", "DELETE /api/people/{id}", "POST /api/people/{id}/invite", "POST /api/people/{id}/reset",
		"PUT /api/people/rules", "PUT /api/people/roles", "PUT /api/people/shared", "DELETE /api/people/requests/{login}",
		"GET /api/me/signin", "PUT /api/me/password", "POST /api/me/account", "POST /api/me/totp", "PUT /api/me/totp", "DELETE /api/me/totp",
		"POST /api/me/recovery", "POST /api/me/signout",
		"GET /api/setup", "PUT /api/setup/draft", "POST /api/setup/leave", "POST /api/setup/apply", "POST /api/setup/retry",
		"GET /api/setup/tailscale", "POST /api/setup/tailscale",
		// An access token would outlive the key that made it.
		"POST /api/git/tokens",
		"GET /api/git/aur-key", "POST /api/git/aur-key", "DELETE /api/git/aur-key")
	add(cliLook,
		"GET /api/me", "GET /api/state", "GET /api/ui", "GET /api/wallpaper", "GET /api/changelog", "GET /api/digest", "GET /api/catalogue", "GET /api/apps/defaults", "GET /api/store",
		"GET /api/updates", "GET /api/release", "GET /api/models",
		"GET /api/actions", "POST /api/actions/check", "POST /api/actions", "GET /api/actions/{id}", // cliMayAct decides
		"GET /api/git/repos", "GET /api/git/repos/{name}", "GET /api/git/repos/{name}/commits", "GET /api/git/repos/{name}/last", "GET /api/git/activity",
		"GET /api/git/repos/{name}/pulls", "GET /api/git/repos/{name}/pulls/{number}", "GET /api/git/trash",
		"GET /api/git/repos/{name}/releases", "GET /api/git/repos/{name}/release-notes", "GET /api/git/mirror", "GET /api/git/repos/{name}/mirror",
		"GET /api/git/repos/{name}/todo", "GET /api/git/repos/{name}/webhooks", "GET /api/git/signing-keys", "GET /api/git/repos/{name}/deps",
		"GET /api/git/repos/{name}/builds", "GET /api/git/repos/{name}/build-settings", "GET /api/git/builds", "GET /api/git/pipelines", "GET /api/git/builds/{id}",
		"GET /api/git/builds/{id}/record", "GET /api/git/builds/{id}/record/{part}", "GET /api/git/build-key", "GET /api/git/repos/{name}/starter",
		"GET /api/usage", "GET /api/notices", // only the host of the address is told
		"GET /api/git/repos/{name}/secrets") // their names; the values are never told
	add(cliFull,
		"POST /api/cli/git",
		"PUT /api/ui", "PUT /api/wallpaper", "POST /api/wake", "POST /api/assistant", "GET /api/chat", "POST /api/chat", "DELETE /api/chat",
		"GET /api/chat/{id}", "PATCH /api/chat/{id}", "DELETE /api/chat/{id}", "POST /api/chat/{id}/messages", "POST /api/models",
		"PUT /api/models/default", "PUT /api/models/{id}", "DELETE /api/models/{id}", "POST /api/models/probe", "POST /api/models/test",
		"POST /api/models/{id}/pull", "POST /api/store/refresh", "POST /api/store/preview", "POST /api/apps/preview", "POST /api/apps/pin", "PUT /api/apps/defaults", "POST /api/updates/check",
		"POST /api/release/check", "GET /api/changelog/{id}", "GET /api/gateway-log", "GET /api/model-use", "GET /api/model-reports", "GET /api/files/transfers", "GET /api/files/download", "GET /api/files/view", "GET /api/files/thumb", "GET /api/files/sizes", "POST /api/files/copy", "PUT /api/files/upload", "GET /api/terminal",
		"POST /api/terminal", "GET /api/terminal/{id}/output", "POST /api/terminal/{id}/input", "POST /api/terminal/{id}/resize",
		"DELETE /api/terminal/{id}", "GET /api/git/repos/{name}/tree", "GET /api/git/repos/{name}/blob", "GET /api/git/repos/{name}/commit/{sha}",
		"GET /api/git/repos/{name}/archive", "GET /api/git/repos/{name}/compare", "POST /api/git/repos/{name}/pulls",
		"PUT /api/git/repos/{name}/pulls/{number}", "POST /api/git/repos/{name}/pulls/{number}/notes",
		"DELETE /api/git/repos/{name}/pulls/{number}/notes/{id}", "GET /api/git/repos/{name}/releases/{id}/files/{file}", "GET /api/git/repos/{name}/releases/{id}/aur/{package}",
		"POST /api/git/repos/{name}/releases", "PUT /api/git/repos/{name}/releases/{id}", "POST /api/git/repos/{name}/releases/{id}/github",
		"PUT /api/git/repos/{name}/releases/{id}/files/{file}", "PUT /api/git/me", "GET /api/git/tokens", "DELETE /api/git/tokens/{id}", "PUT /api/git/mirror/token",
		"PUT /api/git/repos/{name}/mirror/token", "DELETE /api/git/repos/{name}/mirror/token", "PUT /api/git/repos/{name}/file", "GET /api/git/search", "GET /api/git/repos/{name}/blame", "GET /api/git/github/repos",
		"PUT /api/git/signing-keys", "POST /api/git/repos/{name}/deps/check", "POST /api/git/repos/{name}/todo", "PUT /api/git/repos/{name}/todo/{id}", "DELETE /api/git/repos/{name}/todo/{id}",
		"POST /api/git/repos/{name}/webhooks", "DELETE /api/git/repos/{name}/webhooks/{id}", "POST /api/git/repos/{name}/webhooks/{id}/test",
		"DELETE /api/git/mirror/token", "POST /api/git/repos/{name}/mirror/copy", "POST /api/git/repos/{name}/mirror/pull", "GET /api/git/builds/{id}/log",
		"GET /api/git/builds/{id}/artifacts", "POST /api/git/repos/{name}/builds", "POST /api/git/builds/{id}/cancel", "POST /api/git/builds/{id}/again",
		"POST /api/notices/read", "POST /api/notices/test", "PUT /api/notices/address", "DELETE /api/notices/address", "PUT /api/notices/kinds",
		"PUT /api/git/repos/{name}/secrets/{key}", "DELETE /api/git/repos/{name}/secrets/{key}")
	return m
}()

// cliQuiet are requests that change nothing worth a line in the log, or
// that would fill it.
var cliQuiet = map[string]bool{
	"POST /api/cli/git": true, // git asks every time; what it does is logged
	"POST /api/actions": true, "POST /api/actions/check": true, "POST /api/wake": true,
	"POST /api/models/probe": true, "POST /api/models/test": true, "POST /api/store/preview": true, "POST /api/apps/preview": true, "POST /api/apps/pin": true,
	"POST /api/chat": true, "PATCH /api/chat/{id}": true, "POST /api/chat/{id}/messages": true, "POST /api/assistant": true,
	"POST /api/terminal/{id}/input": true, "POST /api/terminal/{id}/resize": true, "PUT /api/ui": true,
}
