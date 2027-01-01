package gateway

import (
	"encoding/json"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"cirrusux/internal/githost"
	"cirrusux/internal/snapshot"
)

// What each action is, for whoever asks before taking one by name: the
// command line tool. The panel's own confirmations are in web/src.

type actionAbout struct {
	About string
	// Args are the arguments it takes, those that may be left out in
	// brackets.
	Args string
	// Undo: Activity offers to undo it. For most of the gateway's own
	// actions that is only known once they have run.
	Undo bool
	// Final gives the word to type before something that can't be brought
	// back.
	Final func(args map[string]string) string
}

func argOf(key string) func(map[string]string) string {
	return func(a map[string]string) string { return a[key] }
}

var actionAbouts = map[string]actionAbout{
	"stay_awake":         {About: "Keep the server awake. minutes is 30, 120 or forever", Args: "minutes", Undo: true},
	"allow_sleep":        {About: "Let the server sleep when idle again"},
	"sleep_now":          {About: "Put the server to sleep. Its apps stop answering until it wakes"},
	"container_start":    {About: "Start a container", Args: "name", Undo: true},
	"container_stop":     {About: "Stop a container. The app in it stops answering until it is started", Args: "name", Undo: true},
	"container_restart":  {About: "Restart a container. The app in it is away for a moment", Args: "name"},
	"backup_run":         {About: "Start the system backup"},
	"backup_copy_set":    {About: "Copy every backup to a second place too. mode is sftp or s3; keep is how many copies stay there, 0 for all. The secret key of a bucket is asked for in the panel only", Args: "mode keep [name port user file] [url region bucket key file]"},
	"backup_copy_off":    {About: "Stop copying backups. The copies already there stay"},
	"backup_copy_now":    {About: "Copy the backups to their second place now"},
	"passwords_set":      {About: "Copy Proton Pass to the server before each backup, encrypted. The access token is asked for in the panel only"},
	"passwords_off":      {About: "Stop copying Proton Pass and delete its token from the server. The copies stay"},
	"passwords_now":      {About: "Copy Proton Pass to the server now"},
	"passwords_signin":   {About: "Start signing the server in to Proton Pass, to choose the vaults to copy. passwords_progress gives the page to sign in at"},
	"passwords_progress": {About: "How that sign-in is getting on, as JSON"},
	"passwords_choose":   {About: "Choose the vaults to copy. options is their places in the list passwords_progress gives, from 0, such as 0,2", Args: "options"},
	"passwords_cancel":   {About: "Stop that sign-in and sign the server out of Proton"},
	"backup_check":       {About: "Check that a backup opens with your key. The key is asked for in the panel only", Args: "file"},
	"app_restore":        {About: "Put an app's files back from a backup. The key is asked for in the panel only", Args: "app file"},
	"av_run":             {About: "Start a virus scan. It can take an hour or more, and only reports"},
	"app_install":        {About: "Install an app from CirrusStore. options is JSON", Args: "app [store] [options]", Undo: true},
	"app_update":         {About: "Move an installed app to another version, as GET /api/updates gives it. Its data is backed up first. For the previous version, data=before also puts back its data from before the update", Args: "app tag digest [store] [data]", Undo: true},
	"app_own":            {About: "Run an image of your own, or change that app. definition is JSON (docs/APPS.md). Root must allow it on the server", Args: "app definition [options]", Undo: true},
	"app_configure":      {About: "Change an installed app's settings and restart it. options is JSON, all of them", Args: "app options", Undo: true},
	"vault_forget":       {About: "Delete for good the secrets kept for an app that was removed. Its archived folder and backups may not run again without them", Args: "app", Final: argOf("app")},
	"app_password":       {About: "Give an app a new password to sign in with, and restart it. The panel shows it, once", Args: "app"},
	"app_remove":         {About: "Remove an app. Its folder is kept in the archive", Args: "app"},
	"os_check":           {About: "Look for updates to the operating system"},
	"os_upgrade":         {About: "Install the operating system's updates. This can't be undone, and services may restart"},
	"storage_scan":       {About: "Measure the storage and list the archive"},
	"archive_delete":     {About: "Delete an entry from the archive for good", Args: "name", Final: argOf("name")},
	"logs":               {About: "Recent log lines. source is container:NAME or unit:cirrusux-NAME.service", Args: "source [lines]"},
	"egress_report":      {About: "Report which addresses the containers reach. It takes up to three minutes"},

	"ssh_key_add":    {About: "Let an SSH key into an account of the server", Args: "user key", Undo: true},
	"ssh_key_remove": {About: "Take an SSH key out of an account", Args: "user fingerprint", Undo: true},
	"account_lock":   {About: "Lock an account of the server, so nobody signs in to it", Args: "user", Undo: true},
	"account_unlock": {About: "Unlock an account of the server", Args: "user", Undo: true},
	"account_create": {About: "Make an account on the server. Off while the panel is for one person", Args: "user role", Undo: true},
	"account_remove": {About: "Remove an account of the server. Its home folder is kept", Args: "user"},

	"net_dns_set":       {About: "Set the server's DNS servers. It goes back in two minutes unless net_confirm keeps it. - is none", Args: "servers search", Undo: true},
	"net_tailscale_set": {About: "Set whether the server takes DNS and subnet routes from the tailnet, yes or no. It goes back in two minutes unless net_confirm keeps it", Args: "dns routes", Undo: true},
	"net_confirm":       {About: "Keep the network change that is being tried"},
	"net_revert":        {About: "Undo the network change that is being tried"},

	"self_upgrade":     {About: "Upgrade CirrusUX on the server to a release, such as v1.2.0", Args: "version", Undo: true},
	"self_rollback":    {About: "Put CirrusUX on the server back to the release before", Undo: true},
	"gateway_upgrade":  {About: "Upgrade CirrusUX on the gateway to a release, such as v1.2.0", Args: "version", Undo: true},
	"gateway_rollback": {About: "Put CirrusUX on the gateway back to the release before", Undo: true},

	"transfers":     {About: "Read the history of file transfers"},
	"files_places":  {About: "List the drives and the deleted files"},
	"files_list":    {About: "List a folder: at most 500 things, the first by sort (name, size or modified; down=1 turns it round)", Args: "file [match] [sort] [down]"},
	"files_folder":  {About: "Make a folder", Args: "file"},
	"files_move":    {About: "Move or rename a file or folder", Args: "file to", Undo: true},
	"files_permit":  {About: "Change who can use a file: three digits now (was) and after (mode), such as 755", Args: "file was mode", Undo: true},
	"files_delete":  {About: "Delete a file or folder. It is kept in Deleted files", Args: "file", Undo: true},
	"files_restore": {About: "Put back a deleted file. trash is its number; to is another name in its folder, if its own is taken", Args: "trash [file] [to]"},
	"files_purge":   {About: "Delete a deleted file for good", Args: "trash file", Final: func(a map[string]string) string { return path.Base(a["file"]) }},

	"git_create":         {About: "Make an empty repository", Args: "name [description]", Undo: true},
	"git_import_github":  {About: "Copy a repository from GitHub, once, signing in with the GitHub token set for copies if there is one. copy=on also sets it as the place the repository is copied to", Args: "name url [copy]", Undo: true},
	"git_import":         {About: "Copy a repository from an address, once", Args: "name url", Undo: true},
	"git_rename":         {About: "Rename a repository. Clones need its new address", Args: "name to", Undo: true},
	"git_delete":         {About: "Delete a repository. It is kept in Deleted repositories", Args: "name", Undo: true},
	"git_restore":        {About: "Put back a deleted repository. trash is its number, from GET /api/git/trash", Args: "trash", Undo: true},
	"git_purge":          {About: "Delete a deleted repository for good", Args: "trash", Final: func(a map[string]string) string { return githost.TrashName(a["trash"]) }},
	"git_trash_empty":    {About: "Delete for good every repository deleted more than so many days ago", Args: "days", Final: func(map[string]string) string { return "empty" }},
	"git_check":          {About: "Read a repository whole, to see that nothing in it is damaged", Args: "name"},
	"git_describe":       {About: "Change a repository's description", Args: "name [description]", Undo: true},
	"git_default_branch": {About: "Choose a repository's default branch", Args: "name branch", Undo: true},
	"git_links":          {About: "Say which words in commit messages become links. links is rules written PREFIX=address with <num> where the number goes, separated by spaces; empty removes them", Args: "name [links]", Undo: true},
	"git_push_rules":     {About: "Say what a push may bring. secrets is on or off; max_file is the largest file in MiB, 0 for no limit; blocked is file names such as .env *.pem", Args: "name secrets max_file [blocked]", Undo: true},
	"git_protect":        {About: "Say what a push may not rewrite. mode is default, all or off; tags is versions, all or off", Args: "name mode [tags]", Undo: true},
	"git_branch_create":  {About: "Make a branch at a branch, tag or commit; the default branch if ref is left out", Args: "name branch [ref]", Undo: true},
	"git_revert":         {About: "Add a commit to a branch that takes back what one of its commits did", Args: "name branch sha", Undo: true},
	"git_rebase":         {About: "Replay a branch's own commits on top of another branch, tag or commit. Its old commits are replaced", Args: "name branch ref"},
	"git_branch_delete":  {About: "Delete a branch. Its commits are kept for 30 days", Args: "name branch", Undo: true},
	"git_tag_create":     {About: "Make a tag, of the default branch if ref is left out. It can start builds", Args: "name tag [ref] [message]", Undo: true},
	"git_tag_delete":     {About: "Delete a tag. Its commit is kept for 30 days", Args: "name tag", Undo: true},
	"git_ref_restore":    {About: "Put back a deleted branch or tag", Args: "name ref sha", Undo: true},

	"git_pull_merge":   {About: "Merge a pull request. method is merge, squash or forward", Args: "name number method", Undo: true},
	"git_pull_unmerge": {About: "Undo the merge of a pull request", Args: "name number"},
	"git_pull_wait":    {About: "Merge a pull request once its builds pass. method is merge, squash or forward", Args: "name number method", Undo: true},
	"git_pull_unwait":  {About: "Stop a pull request waiting to merge", Args: "name number"},

	"git_release_delete":       {About: "Delete a release. It can be put back", Args: "name id tag", Undo: true},
	"git_release_restore":      {About: "Put back a deleted release", Args: "name id tag"},
	"git_release_file_delete":  {About: "Delete a file of a release. It can be put back", Args: "name id tag file", Undo: true},
	"git_release_file_restore": {About: "Put back a deleted file of a release", Args: "name id tag file"},
	"git_aur_submit":           {About: "Submit a release's AUR package to the Arch User Repository, for everyone. base is the AUR's commit it was compared with, as GET /api/git/repos/{name}/releases/{id}/aur/{package} gives it. It can't be taken back", Args: "name id tag package [base]", Final: argOf("package")},

	"git_build_settings": {About: "Say when a repository's builds run by themselves, yes or no to each. What is left out is off", Args: "name on_push wake [on_schedule] [tag_from] [require]", Undo: true},
	"git_mirror":         {About: "Copy a repository to GitHub or another Git server. mode is green, always, timer or off; pull is hours between bring-ins, or minutes such as 5m; report yes shows build results on GitHub. No url stops it", Args: "name [url] [mode] [hours] [pull] [report]", Undo: true},
	"git_mirror_default": {About: "Say when repositories are copied to GitHub, unless one says otherwise", Args: "mode [hours]", Undo: true},
}

type actionView struct {
	Action   string `json:"action"`
	About    string `json:"about"`
	Args     string `json:"args"`
	ReadOnly bool   `json:"readOnly"`
	Undo     bool   `json:"undo"`
	Final    bool   `json:"final"`
}

func viewAction(name string) actionView {
	x := actionAbouts[name]
	return actionView{Action: name, About: x.About, Args: x.Args, ReadOnly: actionSpecs[name].readOnly, Undo: x.Undo, Final: x.Final != nil}
}

// listActions is every action the asker may take.
func (s *Server) listActions(w http.ResponseWriter, r *http.Request) {
	refused := s.refusedTo(accessOf(r))
	out, snap := []actionView{}, s.store.Snapshot()
	for name, spec := range actionSpecs {
		if !slices.Contains(refused, name) && cliMayAct(r, name, spec) && notSetUp(name, snap) == "" {
			out = append(out, viewAction(name))
		}
	}
	slices.SortFunc(out, func(a, b actionView) int { return strings.Compare(a.Action, b.Action) })
	writeJSON(w, out)
}

// checkAction says what an action would do, and whether it can be done
// now, without doing it.
func (s *Server) checkAction(w http.ResponseWriter, r *http.Request) {
	var req ActionReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	final := ""
	if f := actionAbouts[req.Action].Final; f != nil {
		if final = f(req.Args); req.Args != nil {
			req.Args["confirm"] = final // it is asked for next
		}
	}
	snap := s.store.Snapshot()
	clean, spec, err := req.Validate(snap)
	switch {
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case !s.mayAct(accessOf(r), clean):
		http.Error(w, s.refusal(clean.Action), http.StatusForbidden)
		return
	case !cliMayAct(r, clean.Action, spec):
		problem(w, http.StatusForbidden, "level", onlyLooks)
		return
	}
	if err := s.checkSelf(clean, snap); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if spec.local == nil {
		if msg := s.agentRefuses(clean.Action, snap); msg != "" {
			http.Error(w, msg, http.StatusConflict)
			return
		}
		if s.sayAsleep(w, clean.Action, snap) {
			http.Error(w, s.serverName()+" isn't awake. Wake it first.", http.StatusConflict)
			return
		}
	}
	writeJSON(w, map[string]any{"action": viewAction(clean.Action), "log": s.label(spec, clean.Args), "type": final, "server": s.serverName()})
}

// sayAsleep marks a refusal as the server being asleep, if it is.
func (s *Server) sayAsleep(w http.ResponseWriter, action string, snap *snapshot.Snapshot) bool {
	if s.agentRefuses(action, snap) != "" || s.power.View(time.Now(), snap).State == "awake" {
		return false
	}
	w.Header().Set(problemHeader, "asleep")
	return true
}

// suggested goes in the log for what a model proposed and the person
// confirmed.
func suggested(r *http.Request) string {
	if r.URL.Query().Get("suggested") == "1" {
		return " (suggested by the assistant)"
	}
	return ""
}
