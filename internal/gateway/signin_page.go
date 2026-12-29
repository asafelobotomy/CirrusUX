package gateway

import (
	"html/template"
	"log/slog"
	"net/http"
	"strings"
)

// signView is one page of signing in. The pages need no script: plain
// forms, which the panel's Content-Security-Policy allows (form-action
// 'self', inline styles).
type signView struct {
	Page, Msg, Name, ID string
	// The first page: whether people have passwords of their own, and
	// whether the shared one works.
	People, Shared   bool
	One              bool // the panel is for one person
	SharedUser, Stay string
	QR, Secret       string
	Codes            []string
	// Made: the owner has just made this account, and is still signed in
	// with the home network password.
	Made bool

	Server string
}

func (v signView) Picture() template.HTML { return template.HTML(v.QR) } // drawn by internal/qr

// File is the recovery codes as something to save.
func (v signView) File() template.URL {
	return template.URL("data:text/plain;charset=utf-8," + strings.ReplaceAll("CirrusUX recovery codes for "+v.ID+". Each works once.", " ", "%20") +
		"%0A%0A" + strings.Join(v.Codes, "%0A") + "%0A") // letters, digits and dashes
}

func (s *Server) signPage(w http.ResponseWriter, code int, v signView) {
	v.Server = s.serverName()
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	// So the form's post carries its real Origin.
	h.Set("Referrer-Policy", "same-origin")
	w.WriteHeader(code)
	if err := signTmpl.Execute(w, v); err != nil {
		slog.Warn("sign-in page", "err", err)
	}
}

// The colours are the panel's own (web/src/lib/theme), written out because
// this page stands alone.
var signTmpl = template.Must(template.New("sign").Parse(signSource))

const signSource = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark">
<title>Sign in · {{.Server}} · CirrusUX</title>
<link rel="icon" href="/favicon.svg">
<style>
:root{color-scheme:dark;--bg:#0f1117;--card:#171a22;--line:#2a2f3b;--text:#e8eaf0;--soft:#9aa1b2;--accent:#8fa2ff;--ink:#0f1117;--field:#11141b;--bad:#ff8f8f}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;padding:1rem;font:16px/1.5 Inter,system-ui,sans-serif;background:var(--bg);color:var(--text)}
main{width:min(26rem,100%);padding:2rem;border:1px solid var(--line);border-radius:16px;background:var(--card)}
header{display:flex;align-items:center;gap:.75rem;margin-bottom:1.25rem}header img{width:2.25rem;height:2.25rem}
header b{display:block;line-height:1.2}
h1{font-size:1.4rem;line-height:1.25;margin:0 0 .4rem}p{margin:.5rem 0}.soft{color:var(--soft);font-size:.9rem}
label{display:block;margin:1rem 0 .35rem;font-weight:600;font-size:.9rem}
input[type=text],input[type=password]{width:100%;min-height:2.75rem;padding:.5rem .75rem;font:inherit;border-radius:10px;border:1px solid var(--line);background:var(--field);color:inherit}
input.code{font:600 1.4rem/1 "JetBrains Mono",ui-monospace,monospace;letter-spacing:.25em;text-align:center}
:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.tick{display:flex;gap:.6rem;align-items:flex-start;font-weight:400}.tick input{margin:.3rem 0 0;accent-color:var(--accent)}
button{margin-top:1.25rem;width:100%;min-height:2.75rem;font:inherit;font-weight:600;border:0;border-radius:10px;background:var(--accent);color:var(--ink);cursor:pointer}
a{color:var(--accent)}
.msg{padding:.6rem .75rem;border-radius:10px;border:1px solid var(--bad);color:var(--bad)}
code,.codes{font-family:"JetBrains Mono",ui-monospace,monospace;font-size:.9em}
.qr{display:block;width:12rem;margin:1rem auto;border-radius:10px;overflow:hidden}.qr svg{display:block}
.codes{display:grid;grid-template-columns:1fr 1fr;gap:.5rem;margin:1rem 0;padding:1rem;border:1px solid var(--line);border-radius:10px;list-style:none}
@media print{body{background:#fff;color:#000}form,.noprint{display:none}}
</style></head>
<body><main>
<header><img src="/favicon.svg" alt=""><div><b>CirrusUX</b><span class="soft">{{.Server}}{{if eq .Page "asked"}}{{else}}, on your own network{{end}}</span></div></header>
{{define "msg"}}{{if .Msg}}<p class="msg" role="alert">{{.Msg}}</p>{{end}}{{end}}
{{define "new"}}
<input type="text" name="username" value="{{.ID}}" autocomplete="username" hidden>
<label for="new">New password</label>
<input type="password" id="new" name="new" autocomplete="new-password" minlength="12" required autofocus>
<p class="soft">At least 12 characters. Longer is stronger.</p>
<label for="again">Repeat password</label>
<input type="password" id="again" name="again" autocomplete="new-password" minlength="12" required>
{{end}}

{{if eq .Page "nopassword"}}
<h1>No password yet</h1>
<p>On the server, run:</p>
<p><code>sudo cirrusux-setup panel-passwd</code></p>
<p class="soft">Then reload this page.</p>

{{else if eq .Page "away"}}
<h1>Passwords work at home only</h1>
<p>Away from home, open the panel with Tailscale.</p>

{{else if eq .Page "sharedname"}}
<h1>Passwords don't work at this name</h1>
<p>Your apps have HTTPS addresses under the same name, and your browser would send them your sign-in. Open the panel with Tailscale, or at the server's own address on your network.</p>

{{else if eq .Page "nolink"}}
<h1>This link doesn't work any more</h1>
<p>It was used, or is older than 48 hours. Ask for a new one.</p>
<p><a href="/signin">Sign in</a></p>

{{else if eq .Page "asked"}}
<h1>You've asked to be let in</h1>
<p>You're signed in to Tailscale as <b>{{.Name}}</b>, but {{.Server}} doesn't know you yet.</p>
<p>An owner can see your request on the People page. Once they add you, open this page again.</p>

{{else if eq .Page "signin"}}
<h1>{{if .People}}Sign in{{else}}Sign in with the home network password{{end}}</h1>
{{template "msg" .}}
<form method="post" action="/signin">
{{if .People}}
<label for="username">Sign-in name</label>
<input type="text" id="username" name="username" value="{{.Name}}" autocomplete="username" autocapitalize="none" spellcheck="false" required{{if not .Name}} autofocus{{end}}>
{{else}}
<input type="text" name="username" value="{{.SharedUser}}" autocomplete="username" hidden>
<input type="hidden" name="shared" value="1">
{{end}}
<label for="password">Password</label>
<input type="password" id="password" name="password" autocomplete="current-password" required{{if or .Name (not .People)}} autofocus{{end}}>
{{if .People}}<label class="tick"><input type="checkbox" name="trust" value="1"> <span>Stay signed in on this device for {{.Stay}}</span></label>{{end}}
<button type="submit">Sign in</button>
</form>
{{if .People}}<p class="soft">Forgot it? {{if .One}}Use the home network password, which <code>sudo cirrusux-setup panel-passwd</code> sets on the server.{{else}}An owner can send you a new link from the People page.{{end}}</p>
{{if .Shared}}<p class="soft"><a href="/signin?shared=1">Use the home network password</a></p>{{end}}{{end}}

{{else if eq .Page "code"}}
<h1>Enter your code</h1>
<p class="soft">The 6 digits in your authenticator app, or a recovery code.</p>
{{template "msg" .}}
<form method="post" action="/signin/next">
<label for="code">Code</label>
<input class="code" type="text" id="code" name="code" autocomplete="one-time-code" autocapitalize="none" spellcheck="false" maxlength="20" required autofocus>
<button type="submit">Continue</button>
</form>
<p class="soft"><a href="/signin">Start again</a></p>

{{else if eq .Page "setup"}}
<h1>Set up sign-in codes</h1>
<p>This server asks for a code after your password. Scan this with an authenticator app.</p>
<p class="soft">An authenticator app is a phone app that shows a new 6-digit code every 30 seconds, such as Aegis, 2FAS or Google Authenticator. Many password managers do it too.</p>
{{template "msg" .}}
<div class="qr" role="img" aria-label="QR code for your authenticator app">{{.Picture}}</div>
<p class="soft">Can't scan? Type this key instead:<br><code>{{.Secret}}</code></p>
<form method="post" action="/signin/next">
<label for="code">6-digit code</label>
<input class="code" type="text" id="code" name="code" inputmode="numeric" autocomplete="one-time-code" maxlength="7" required autofocus>
<button type="submit">Turn on codes</button>
</form>
{{if .Made}}<p class="soft"><a href="/">Not now</a>. Your account is saved. The home network password works until you finish here.</p>
{{else}}<p class="soft"><a href="/signin">Start again</a></p>{{end}}

{{else if eq .Page "recovery"}}
<h1>Save your recovery codes</h1>
<p>For when you lose your phone. Each works once. They aren't shown again.</p>
{{template "msg" .}}
<ul class="codes">{{range .Codes}}<li>{{.}}</li>{{end}}</ul>
<p class="noprint"><a download="cirrusux-recovery-codes.txt" href="{{.File}}">Download</a> or print them.</p>
<form method="post" action="/signin/next">
<label class="tick"><input type="checkbox" name="saved" value="1" required> <span>I saved these codes</span></label>
<button type="submit">Continue</button>
</form>

{{else if eq .Page "password"}}
<h1>Choose your password</h1>
<p>Hello {{.Name}}. Your first password was temporary.</p>
{{template "msg" .}}
<form method="post" action="/signin/next">
{{template "new" .}}
<button type="submit">Save and continue</button>
</form>

{{else if eq .Page "join"}}
<h1>Hello {{.Name}}</h1>
<p>Choose a password for {{.Server}}. Your sign-in name is <b>{{.ID}}</b>.</p>
{{template "msg" .}}
<form method="post">
{{template "new" .}}
<button type="submit">Save and continue</button>
</form>
{{end}}
</main></body></html>
`
