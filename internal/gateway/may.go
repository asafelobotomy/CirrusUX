package gateway

import (
	"net/http"
	"slices"
	"strings"

	"cirrusux/internal/people"
)

// What each person may do is decided here, on every request: the panel
// hides what a person can't use, but that protects nothing. Every /api/
// route and every action has a line below, and one without a line is for
// owners only.

// need reports whether a person may make a request.
type need func(s *Server, a people.Access, r *http.Request) bool

func at(area, level string) need {
	return func(_ *Server, a people.Access, _ *http.Request) bool { return a.At(area, level) }
}

func anyOf(list ...need) need {
	return func(s *Server, a people.Access, r *http.Request) bool {
		return slices.ContainsFunc(list, func(n need) bool { return n(s, a, r) })
	}
}

func anyone(*Server, people.Access, *http.Request) bool { return true }

func owners(_ *Server, a people.Access, _ *http.Request) bool { return a.Owner() }

// mayWrite reports whether a person may change a repository.
func (s *Server) mayWrite(a people.Access, repo string) bool {
	return a.At(people.Code, people.All) || a.At(people.Code, people.Own) && repo != "" && s.people.RepoOf(repo) == a.ID
}

func ownRepo(s *Server, a people.Access, r *http.Request) bool {
	return s.mayWrite(a, r.PathValue("name"))
}

func ownBuild(s *Server, a people.Access, r *http.Request) bool {
	if a.At(people.Code, people.All) {
		return true
	}
	if s.builds == nil {
		return false
	}
	b, ok := s.builds.get(r.PathValue("id"))
	return ok && s.mayWrite(a, b.Repo)
}

var (
	seeApps   = at(people.Apps, people.Open)
	runApps   = at(people.Apps, people.Use)
	allApps   = at(people.Apps, people.All)
	seeFiles  = at(people.Files, people.Look)
	seeCode   = at(people.Code, people.Look)
	allCode   = at(people.Code, people.All)
	seeServer = at(people.Server, people.Look)
	allServer = at(people.Server, people.All)
	terminal  = at(people.Terminal, people.Allowed)
)

// routeNeeds is keyed by the pattern a route is registered with.
var routeNeeds = map[string]need{
	"GET /api/me":         anyone,
	"GET /api/state":      anyone, // cut down to what they may see
	"GET /api/ui":         anyone, // their own
	"PUT /api/ui":         anyone,
	"GET /api/wallpaper":  anyone,
	"PUT /api/wallpaper":  anyone,
	"POST /api/wake":      anyone,
	"POST /api/assistant": anyone, // told only what they may see
	// Conversations are each person's own; the models are an owner's to set up.
	"GET /api/chat": anyone, "POST /api/chat": anyone, "DELETE /api/chat": anyone, "GET /api/chat/{id}": anyone,
	"PATCH /api/chat/{id}": anyone, "DELETE /api/chat/{id}": anyone, "POST /api/chat/{id}/messages": anyone,
	"GET /api/models": owners, "POST /api/models": owners, "PUT /api/models/default": owners, "PUT /api/models/{id}": owners,
	"DELETE /api/models/{id}": owners, "POST /api/models/probe": owners, "POST /api/models/test": owners, "POST /api/models/{id}/pull": owners,
	// Connected apps (mcp.go). /mcp itself takes an app's token instead.
	"GET /api/mcp": owners, "PUT /api/mcp": owners, "POST /api/mcp/check": owners, "POST /api/mcp/apps": owners,
	"PUT /api/mcp/apps/{id}": owners, "DELETE /api/mcp/apps/{id}": owners,
	// The command line tool's keys (cli.go).
	"GET /api/vault": owners, "POST /api/vault/apps/{app}/show": owners,
	"GET /api/cli": owners, "POST /api/cli/keys": owners, "PUT /api/cli/keys/{id}": owners, "DELETE /api/cli/keys/{id}": owners,
	"POST /api/cli/git": owners,
	"GET /api/actions":  anyone, "POST /api/actions/check": anyone, // actionNeeds decides
	"GET /api/changelog":      anyone, // cut down
	"GET /api/changelog/{id}": owners, // a connected app's whole command
	"GET /api/gateway-log":    owners,
	"GET /api/model-use":      owners,
	"POST /api/actions":       anyone, // actionNeeds decides
	"GET /api/actions/{id}":   anyone, // their own
	"GET /api/digest":         seeServer, "GET /api/usage": seeServer,
	"GET /api/model-reports":  allServer, // as the logs
	"GET /api/catalogue":      seeApps,
	"GET /api/store":          seeApps,
	"POST /api/store/refresh": allApps, "POST /api/store/preview": allApps, "POST /api/apps/preview": allApps, "POST /api/apps/pin": allApps,
	"GET /api/apps/defaults": seeApps, "PUT /api/apps/defaults": allApps,
	"GET /api/updates":        anyOf(seeApps, seeServer),
	"POST /api/updates/check": anyOf(allApps, allServer),
	"GET /api/notices":        owners, "POST /api/notices/read": owners, "POST /api/notices/test": owners,
	"PUT /api/notices/address": owners, "DELETE /api/notices/address": owners, "PUT /api/notices/kinds": owners,
	"GET /api/release":        seeServer,
	"POST /api/release/check": allServer,

	"GET /api/files/transfers": seeFiles, // cut down
	"GET /api/files/download":  readsFile,
	"GET /api/files/view":      readsFile, "GET /api/files/thumb": readsFile,
	"GET /api/files/sizes": func(_ *Server, a people.Access, r *http.Request) bool {
		return a.MayList(r.URL.Query().Get("path"))
	},
	"POST /api/files/copy": func(_ *Server, a people.Access, r *http.Request) bool {
		q := r.URL.Query()
		return a.MayChange(q.Get("to")) && (a.MayChange(q.Get("path")) || q.Get("move") == "" && a.MayRead(q.Get("path")))
	},
	"PUT /api/files/upload": func(_ *Server, a people.Access, r *http.Request) bool {
		return a.MayChange(r.URL.Query().Get("path"))
	},

	"GET /api/terminal": terminal, "POST /api/terminal": terminal, "GET /api/terminal/{id}/output": terminal,
	"POST /api/terminal/{id}/input": terminal, "POST /api/terminal/{id}/resize": terminal, "DELETE /api/terminal/{id}": terminal,

	"GET /api/git/repos": seeCode, "GET /api/git/repos/{name}": seeCode, "GET /api/git/repos/{name}/tree": seeCode,
	"GET /api/git/repos/{name}/blob": seeCode, "GET /api/git/repos/{name}/blame": seeCode, "GET /api/git/search": seeCode, "GET /api/git/repos/{name}/commits": seeCode, "GET /api/git/repos/{name}/commit/{sha}": seeCode,
	"GET /api/git/repos/{name}/archive": seeCode, "GET /api/git/repos/{name}/last": seeCode, "GET /api/git/activity": seeCode,
	"GET /api/git/repos/{name}/compare": seeCode, "GET /api/git/repos/{name}/pulls": seeCode, "GET /api/git/repos/{name}/pulls/{number}": seeCode,
	"PUT /api/git/repos/{name}/file": ownRepo,
	"GET /api/git/repos/{name}/deps": seeCode, "POST /api/git/repos/{name}/deps/check": ownRepo,
	"GET /api/git/signing-keys": seeCode, "PUT /api/git/signing-keys": allCode,
	"GET /api/git/aur-key": allCode, "POST /api/git/aur-key": allCode, "DELETE /api/git/aur-key": allCode,
	"GET /api/git/repos/{name}/releases/{id}/aur/{package}": ownRepo,
	"GET /api/git/repos/{name}/todo":                        seeCode, "POST /api/git/repos/{name}/todo": ownRepo,
	"PUT /api/git/repos/{name}/todo/{id}": ownRepo, "DELETE /api/git/repos/{name}/todo/{id}": ownRepo,
	"GET /api/git/repos/{name}/webhooks": seeCode, "POST /api/git/repos/{name}/webhooks": ownRepo,
	"DELETE /api/git/repos/{name}/webhooks/{id}": ownRepo, "POST /api/git/repos/{name}/webhooks/{id}/test": ownRepo,
	"POST /api/git/repos/{name}/pulls": ownRepo, "PUT /api/git/repos/{name}/pulls/{number}": ownRepo,
	"POST /api/git/repos/{name}/pulls/{number}/notes": ownRepo, "DELETE /api/git/repos/{name}/pulls/{number}/notes/{id}": ownRepo,
	"GET /api/git/trash":                 seeCode,
	"GET /api/git/repos/{name}/releases": seeCode, "GET /api/git/repos/{name}/releases/{id}/files/{file}": seeCode,
	"GET /api/git/repos/{name}/release-notes": ownRepo, "POST /api/git/repos/{name}/releases": ownRepo, "PUT /api/git/repos/{name}/releases/{id}": ownRepo,
	"POST /api/git/repos/{name}/releases/{id}/github": ownRepo, "PUT /api/git/repos/{name}/releases/{id}/files/{file}": ownRepo,
	// Their own profile and tokens. A token never does more than its owner.
	"PUT /api/git/me": seeCode, "GET /api/git/tokens": seeCode, "POST /api/git/tokens": seeCode, "DELETE /api/git/tokens/{id}": seeCode,
	"GET /api/git/mirror": seeCode, "GET /api/git/repos/{name}/mirror": seeCode,
	"PUT /api/git/mirror/token": allCode, "DELETE /api/git/mirror/token": allCode,
	"GET /api/git/github/repos":              allCode,
	"PUT /api/git/repos/{name}/mirror/token": allCode, "DELETE /api/git/repos/{name}/mirror/token": allCode,
	"POST /api/git/repos/{name}/mirror/copy": ownRepo, "POST /api/git/repos/{name}/mirror/pull": ownRepo,

	"GET /api/git/repos/{name}/builds": seeCode, "GET /api/git/repos/{name}/build-settings": seeCode, "GET /api/git/builds": seeCode,
	"GET /api/git/pipelines": seeCode, "GET /api/git/builds/{id}": seeCode, "GET /api/git/builds/{id}/log": seeCode,
	"GET /api/git/builds/{id}/artifacts": seeCode, "GET /api/git/builds/{id}/record": seeCode, "GET /api/git/builds/{id}/record/{part}": seeCode,
	"GET /api/git/build-key":            seeCode,
	"POST /api/git/repos/{name}/builds": ownRepo, "POST /api/git/builds/{id}/cancel": ownBuild, "POST /api/git/builds/{id}/again": ownBuild,
	"GET /api/git/repos/{name}/starter": seeCode,
	"GET /api/git/repos/{name}/secrets": ownRepo, "PUT /api/git/repos/{name}/secrets/{key}": ownRepo, "DELETE /api/git/repos/{name}/secrets/{key}": ownRepo,

	"GET /api/people": owners, "POST /api/people": owners, "PUT /api/people/{id}": owners, "DELETE /api/people/{id}": owners,
	"POST /api/people/{id}/invite": owners, "POST /api/people/{id}/reset": owners, "PUT /api/people/rules": owners, "PUT /api/people/roles": owners,
	"PUT /api/people/shared": owners, "DELETE /api/people/requests/{login}": owners,
	"GET /api/setup": owners, "PUT /api/setup/draft": owners, "POST /api/setup/leave": owners, "POST /api/setup/apply": owners, "POST /api/setup/retry": owners,
	"GET /api/setup/tailscale": owners, "POST /api/setup/tailscale": owners,
	// Their own sign-in.
	"GET /api/me/signin": anyone, "POST /api/me/account": owners, "PUT /api/me/password": anyone, "POST /api/me/totp": anyone, "PUT /api/me/totp": anyone,
	"DELETE /api/me/totp": anyone, "POST /api/me/recovery": anyone, "POST /api/me/signout": anyone,
}

// manyOnly are the routes that are only for a panel with several people.
var manyOnly = map[string]bool{
	"POST /api/people": true, "POST /api/people/{id}/invite": true, "PUT /api/people/roles": true, "DELETE /api/people/requests/{login}": true,
}

// manyOnlyAction reports an action that would bring in someone new, on a
// panel for one person: making a login account on the server.
func (s *Server) manyOnlyAction(action string) bool {
	return s.people.One && action == "account_create"
}

// refusal says why mayAct refused an action.
func (s *Server) refusal(action string) string {
	if s.manyOnlyAction(action) {
		return "CirrusUX is for one person, so the panel makes no new accounts. On the server, sudo adduser NAME does"
	}
	return mayNot
}

const mayNot = "Your account can't do that. An owner can change it on the People page."

// routes registers /api/ handlers, each behind what its line above asks for.
type routes struct {
	mux *http.ServeMux
	s   *Server
}

func (g routes) HandleFunc(pattern string, h http.HandlerFunc) {
	n, ok := routeNeeds[pattern]
	if !ok {
		n = owners
	}
	g.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if !n(g.s, accessOf(r), r) {
			http.Error(w, mayNot, http.StatusForbidden)
			return
		}
		if g.s.people.One && manyOnly[pattern] {
			http.Error(w, sentence(people.ErrOne.Error()), http.StatusForbidden)
			return
		}
		h(w, r)
	})
}

// actionNeed reports whether a person may take an action. The arguments
// have been checked.
type actionNeed func(s *Server, a people.Access, args map[string]string) bool

func act(n need) actionNeed {
	return func(s *Server, a people.Access, _ map[string]string) bool { return n(s, a, nil) }
}

func changesRepo(s *Server, a people.Access, args map[string]string) bool {
	return s.mayWrite(a, args["name"])
}

func readsFile(_ *Server, a people.Access, r *http.Request) bool {
	return a.MayRead(r.URL.Query().Get("path"))
}

func changesFile(_ *Server, a people.Access, args map[string]string) bool {
	return a.MayChange(args["file"])
}

var actionNeeds = map[string]actionNeed{
	"stay_awake": act(anyOf(runApps, allServer)), "allow_sleep": act(anyOf(runApps, allServer)), "sleep_now": act(allServer),
	"container_start": act(runApps), "container_stop": act(runApps), "container_restart": act(runApps),
	"app_install": act(allApps), "app_update": act(allApps), "app_remove": act(allApps), "app_configure": act(allApps), "app_password": act(owners), "vault_forget": act(owners), "app_own": act(allApps),
	"backup_run": allFiles, "backup_check": allFiles, "backup_copy_now": allFiles, "backup_copy_set": act(allServer), "backup_copy_off": act(allServer),
	"passwords_set": act(allServer), "passwords_off": act(allServer), "passwords_now": act(allServer),
	"passwords_signin": act(allServer), "passwords_progress": act(allServer), "passwords_choose": act(allServer), "passwords_cancel": act(allServer),
	"app_restore": act(allApps), "av_run": act(allServer), "storage_scan": allFiles, "archive_delete": allFiles,
	"os_check": act(allServer), "os_upgrade": act(allServer),
	// Logs can hold a password an app printed, so looking isn't enough.
	"logs": act(allServer), "egress_report": act(allServer),
	"ssh_key_add": act(allServer), "ssh_key_remove": act(allServer), "account_lock": act(allServer), "account_unlock": act(allServer),
	"account_create": act(allServer), "account_remove": act(allServer),
	"net_dns_set": act(allServer), "net_tailscale_set": act(allServer), "net_confirm": act(allServer), "net_revert": act(allServer),
	"self_upgrade": act(allServer), "self_rollback": act(allServer), "gateway_upgrade": act(allServer), "gateway_rollback": act(allServer),

	"transfers":    func(s *Server, a people.Access, _ map[string]string) bool { return a.At(people.Files, people.All) },
	"files_places": act(seeFiles), // cut down in the answer
	"files_list":   func(_ *Server, a people.Access, args map[string]string) bool { return a.MayList(args["file"]) },
	"files_folder": changesFile, "files_permit": changesFile, "files_delete": changesFile,
	"files_move": func(_ *Server, a people.Access, args map[string]string) bool {
		return a.MayChange(args["file"]) && a.MayChange(args["to"])
	},
	// The helper puts back by number, wherever the file came from, so only
	// what this panel itself saw deleted from their folders.
	"files_restore": func(s *Server, a people.Access, args map[string]string) bool {
		return a.At(people.Files, people.All) || a.MayChange(args["file"]) && (args["to"] == "" || a.MayChange(args["to"])) &&
			s.undoes("", "files_restore", args["trash"], args["file"])
	},
	"files_purge": allFiles,

	"git_create":        func(_ *Server, a people.Access, _ map[string]string) bool { return a.At(people.Code, people.Own) },
	"git_import":        func(_ *Server, a people.Access, _ map[string]string) bool { return a.At(people.Code, people.Own) },
	"git_import_github": act(allCode),
	"git_rename":        changesRepo, "git_delete": changesRepo, "git_describe": changesRepo, "git_default_branch": changesRepo,
	"git_protect": changesRepo, "git_branch_create": changesRepo, "git_revert": changesRepo, "git_rebase": changesRepo, "git_push_rules": changesRepo, "git_links": changesRepo, "git_branch_delete": changesRepo, "git_tag_delete": changesRepo, "git_ref_restore": changesRepo,
	"git_pull_merge": changesRepo, "git_pull_unmerge": changesRepo, "git_pull_wait": changesRepo, "git_pull_unwait": changesRepo,
	"git_tag_create": changesRepo, "git_release_delete": changesRepo, "git_release_restore": changesRepo,
	"git_release_file_delete": changesRepo, "git_release_file_restore": changesRepo,
	"git_build_settings": changesRepo,
	"git_restore": func(s *Server, a people.Access, args map[string]string) bool {
		return a.At(people.Code, people.All) || a.At(people.Code, people.Own) && s.undoes(a.ID, "git_restore", args["trash"], "")
	},
	"git_purge": act(allCode), "git_trash_empty": act(allCode),
	"git_check": changesRepo,
	// These choose what the one GitHub token writes to.
	"git_mirror": act(allCode), "git_mirror_default": act(allCode),
	// And this what the one AUR key does.
	"git_aur_submit": act(allCode),
}

func allFiles(_ *Server, a people.Access, _ map[string]string) bool {
	return a.At(people.Files, people.All)
}

func (s *Server) mayAct(a people.Access, q ActionReq) bool {
	if s.manyOnlyAction(q.Action) {
		return false
	}
	if a.Owner() {
		return true
	}
	n, ok := actionNeeds[q.Action]
	return ok && n(s, a, q.Args)
}

// refusedTo lists the actions a person may never take, for the panel to
// switch off their buttons. Changes to files and repositories are left out:
// those depend on which one.
func (s *Server) refusedTo(a people.Access) []string {
	out := []string{}
	for action := range actionNeeds {
		if !strings.HasPrefix(action, "files_") && !strings.HasPrefix(action, "git_") && !s.mayAct(a, ActionReq{Action: action}) {
			out = append(out, action)
		}
	}
	slices.Sort(out)
	return out
}

// undoes reports whether the log offers this very undo: what was deleted,
// under which number, and by whom when who is given.
func (s *Server) undoes(who, action, trash, file string) bool {
	return slices.ContainsFunc(s.store.RecentAudit(auditKeep), func(e AuditEntry) bool {
		u := e.UndoAction
		return u != nil && u.Action == action && (who == "" || e.Who == who) && u.Args["trash"] == trash && u.Args["file"] == file
	})
}

// areaOf is which part of the panel an action belongs to, for the log.
func areaOf(action string) string {
	switch {
	case strings.HasPrefix(action, "files_"), action == "archive_delete", strings.HasPrefix(action, "backup_"):
		return people.Files
	case strings.HasPrefix(action, "git_"), strings.HasPrefix(action, "build_"):
		return people.Code
	case strings.HasPrefix(action, "container_"), strings.HasPrefix(action, "app_"), action == "vault_forget":
		return people.Apps
	}
	return ""
}

const areaPeople = "people"

// auditFor is the log as one person may read it: what they did themselves,
// and what others did in the areas they can see.
func (s *Server) auditFor(a people.Access, n int) []AuditEntry {
	list := s.store.RecentAudit(auditKeep)
	dropNetUndos(list)
	if a.Owner() {
		list = slices.Clone(list[:min(n, len(list))])
		for i := range list {
			if u := list[i].UndoAction; u != nil && s.manyOnlyAction(u.Action) {
				list[i].Undo, list[i].UndoAction = "", nil
			}
		}
		return list
	}
	out := []AuditEntry{}
	for _, e := range list {
		sees := false
		switch e.Area {
		case people.Files:
			sees = a.At(people.Files, people.All)
		case people.Code:
			sees = a.At(people.Code, people.Look)
		case people.Apps:
			sees = a.At(people.Apps, people.Open)
		case "":
			sees = a.At(people.Server, people.Look)
		}
		if !sees && e.Who != a.ID {
			continue
		}
		if e.UndoAction != nil && !s.mayAct(a, *e.UndoAction) {
			e.Undo, e.UndoAction = "", nil
		}
		if out = append(out, e); len(out) == n {
			break
		}
	}
	return out
}
