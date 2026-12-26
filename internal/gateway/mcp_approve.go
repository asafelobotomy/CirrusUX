package gateway

import (
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

// The page where the owner lets an app in, or doesn't. Like the sign-in
// pages it is a plain form with no script.

// appView is one state of that page.
type appView struct {
	Page, Msg string // ask, done, problem
	Request   string
	Name      string
	// Where the app goes next: a program on this computer, or a place.
	Here    bool
	Place   string
	Full    bool // full access is picked to begin with
	Account string
	CLI     bool // the command line tool, not a connected app
	Next    template.URL
	Denied  bool

	Server string
}

func (s *Server) appPage(w http.ResponseWriter, code int, v appView) {
	v.Server = s.serverName()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	if v.Page == "ask" {
		h.Set("Referrer-Policy", "same-origin") // so the form's post carries its real Origin
	}
	w.WriteHeader(code)
	if err := appTmpl.Execute(w, v); err != nil {
		slog.Warn("app sign-in page", "err", err)
	}
}

const nextCookie = "__Host-cirrusux-next"

// approver is the owner answering an app's request. Anyone else has been
// answered.
func (s *Server) approver(w http.ResponseWriter, r *http.Request) (string, bool) {
	a, _, ok := s.whoAsks(r)
	switch {
	case ok && a.Owner():
		return a.ID, true
	case !ok && viaLocal(r):
		if r.Method == http.MethodGet {
			// Sign in first, then come back here (afterSignin).
			setCookie(w, nextCookie, r.URL.Query().Get("request"), int(mcpPendingFor.Seconds()))
		}
		http.Redirect(w, r, "/signin", http.StatusSeeOther)
	default:
		s.appPage(w, http.StatusForbidden, appView{Page: "problem", Msg: "Only this server's owner can connect an app. Sign in as the owner first."})
	}
	return "", false
}

// afterSignin goes on to where the person was headed: an app waiting to be
// let in, or the panel.
func (s *Server) afterSignin(w http.ResponseWriter, r *http.Request) {
	to := "/"
	if c, err := r.Cookie(nextCookie); err == nil {
		setCookie(w, nextCookie, "", -1)
		if _, ok := s.mcpAsks.get(c.Value); ok {
			to = "/oauth/approve?request=" + url.QueryEscape(c.Value)
		}
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

const askGone = "This request expired or was already answered. Start again from the app."

func (s *Server) mcpApprovePage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("request")
	a, ok := s.mcpAsks.get(id)
	if !ok {
		s.appPage(w, http.StatusNotFound, appView{Page: "problem", Msg: askGone})
		return
	}
	if _, ok := s.approver(w, r); !ok {
		return
	}
	v := appView{Page: "ask", Request: id, Name: a.name, Account: s.mcp.read().Account, CLI: a.cli}
	v.Here, v.Place = whereTo(a.redirect)
	v.Full = v.Here
	s.appPage(w, http.StatusOK, v)
}

// whereTo says in words where a redirect goes.
func whereTo(raw string) (here bool, place string) {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return false, raw
	case u.Scheme == "https":
		return false, u.Host
	case u.Scheme == "http":
		return true, u.Host
	}
	return true, u.Scheme + "://"
}

func (s *Server) mcpApprove(w http.ResponseWriter, r *http.Request) {
	if !formSameOrigin(r) {
		http.Error(w, "cross-site request refused", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "That didn't come through. Go back and try again.", http.StatusBadRequest)
		return
	}
	who, ok := s.approver(w, r)
	if !ok {
		return
	}
	a, ok := s.mcpAsks.take(r.PostForm.Get("request"))
	if !ok {
		s.appPage(w, http.StatusNotFound, appView{Page: "problem", Msg: askGone})
		return
	}
	v := appView{Page: "done", Name: a.name, CLI: a.cli}
	v.Here, v.Place = whereTo(a.redirect)
	may := r.PostForm.Get("may")
	if r.PostForm.Get("answer") != "allow" || may != mcpLook && may != mcpFull {
		v.Denied = true
		v.Next = template.URL(a.back(url.Values{"error": {"access_denied"}, "error_description": {"The owner said no"}}))
		s.appPage(w, http.StatusOK, v)
		return
	}
	a.owner, a.may = who, may
	code := newSecret()
	s.mcpAsks.mu.Lock()
	putAsk(&s.mcpAsks.codes, hashToken(code), a, mcpCodeFor)
	s.mcpAsks.mu.Unlock()
	// The scheme was checked when the app registered (checkRedirect).
	v.Next = template.URL(a.back(url.Values{"code": {code}}))
	s.appPage(w, http.StatusOK, v)
}

// The page after the answer sends the browser on with a refresh, not a
// redirect: the panel's Content-Security-Policy lets a form lead only to
// the panel itself. The style is the sign-in pages' own.
var appTmpl = template.Must(template.New("app").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark">
<title>{{if .CLI}}Command line{{else}}Connect an app{{end}} · {{.Server}} · CirrusUX</title>
<link rel="icon" href="/favicon.svg">
{{if .Next}}<meta http-equiv="refresh" content="0;url={{.Next}}">{{end}}
` + pageStyle + `<style>
fieldset{border:0;margin:1.25rem 0 0;padding:0}legend{padding:0;font-weight:600;font-size:.9rem}
.pick{display:flex;align-items:flex-start;gap:.7rem;margin:.6rem 0 0;padding:.8rem .9rem;border:1px solid var(--line);border-radius:10px;font-weight:400;font-size:1rem;cursor:pointer}
.pick:has(:checked){border-color:var(--accent)}.pick input{flex:none;width:auto;margin:.4rem 0 0;accent-color:var(--accent)}
.pick b{display:block}.pick span span{display:block;color:var(--soft);font-size:.9rem}
.no{margin-top:.6rem;background:none;color:var(--text);border:1px solid var(--line)}
b{overflow-wrap:anywhere}
</style></head>
<body><main>
<header><img src="/favicon.svg" alt=""><div><b>CirrusUX</b><span class="soft">{{.Server}}</span></div></header>
{{if eq .Page "problem"}}
<h1>{{if .CLI}}Couldn't sign in the command line{{else}}Couldn't connect the app{{end}}</h1>
<p>{{.Msg}}</p>

{{else if and .CLI (eq .Page "ask")}}
<h1>Let {{.Name}} use {{.Server}}?</h1>
<p>Go on only if you just ran <b>cirrusux login</b> on this computer.</p>
<form method="post" action="/oauth/approve">
<input type="hidden" name="request" value="{{.Request}}">
<fieldset><legend>It may</legend>
<label class="pick"><input type="radio" name="may" value="full" checked><span><b>Full access</b><span>Everything this panel does, except sign-in settings. It asks before each change, unless told not to.</span></span></label>
<label class="pick"><input type="radio" name="may" value="look"><span><b>View only</b><span>See status, apps, backups, repositories and builds. No logs or files, and no changes.</span></span></label>
</fieldset>
<button type="submit" name="answer" value="allow">Let it in</button>
<button class="no" type="submit" name="answer" value="deny">Don't let it in</button>
</form>
<p class="soft">Changes are saved in Activity. Remove it any time in Settings, Command line.</p>

{{else if eq .Page "ask"}}
<h1>Connect {{if .Name}}{{.Name}}{{else}}an app without a name{{end}} to {{.Server}}?</h1>
<p>{{if .Here}}It's a program on this computer{{else}}It's a website, <b>{{.Place}}</b>{{end}}. The app chose its own name, so only continue if you just started this yourself.</p>
<form method="post" action="/oauth/approve">
<input type="hidden" name="request" value="{{.Request}}">
<fieldset><legend>Access</legend>
<label class="pick"><input type="radio" name="may" value="full"{{if .Full}} checked{{end}}><span><b>Full access</b><span>Start and stop apps, wake {{.Server}} or put it to sleep, read logs{{if .Account}}, and run any command as {{.Account}}{{else}}. If you later pick an account for commands in Settings, Connected apps, it can run those too{{end}}. You aren't asked each time.</span></span></label>
<label class="pick"><input type="radio" name="may" value="look"{{if not .Full}} checked{{end}}><span><b>View only</b><span>See the state of {{.Server}}, its apps, backups and disk.</span></span></label>
</fieldset>
<button type="submit" name="answer" value="allow">Connect</button>
<button class="no" type="submit" name="answer" value="deny">Don't connect</button>
</form>
<p class="soft">What it does is saved in Activity. Disconnect it any time in Settings, Connected apps.</p>

{{else if .CLI}}
<h1>{{if .Denied}}Not let in{{else}}{{.Name}} is let in{{end}}</h1>
<p>Go back to the terminal. You can close this page.</p>
<p class="soft">If nothing happened there, <a href="{{.Next}}">send the answer again</a>.</p>

{{else}}
<h1>{{if .Denied}}Not connected{{else}}{{if .Name}}{{.Name}}{{else}}The app{{end}} is connected{{end}}</h1>
<p>{{if .Denied}}The app was refused.{{else}}Go back to the app. You can close this page.{{end}}</p>
<p class="soft">App still waiting? <a href="{{.Next}}">Send the answer again</a>.</p>
{{end}}
</main></body></html>
`))

// pageStyle is shared by the pages that stand outside the panel's app.
var pageStyle = signSource[strings.Index(signSource, "<style>") : strings.Index(signSource, "</style>")+len("</style>")]
