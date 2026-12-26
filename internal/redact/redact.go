// Package redact masks anything identifying or secret in text before it is
// sent to the assistant's API (PLAN §3.6, decision D2: summaries only, IPs/MACs/paths masked).
package redact

import "regexp"

type rule struct {
	re   *regexp.Regexp
	with string
}

// Order matters: secrets first, so a token that contains a path-like or
// IP-like fragment is masked as a whole. rules are the secrets.
var rules = []rule{
	{regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]+`), "Bearer [secret]"},
	// other kinds of login in a header, before the rule below takes the
	// kind for the value and leaves the login
	{regexp.MustCompile(`(?i)\b((?:proxy-)?authorization)\s*[:=]\s*(?:basic|digest|token|negotiate|apikey)\s+[^\s"']+`), "$1 [secret]"},
	// key=value / key: value pairs whose key looks secret
	{regexp.MustCompile(`(?i)\b([A-Z0-9_]*(?:PASS(?:WORD)?|SECRET|TOKEN|API[_-]?KEY|AUTH|PRIVATE[_-]?KEY|COOKIE|SESSION)[A-Z0-9_]*)\s*[:=]\s*("[^"]*"|'[^']*'|\S+)`), "$1=[secret]"},
	// The same as an option of a command: --password x, --db-token x
	{regexp.MustCompile(`(?i)(^|\s)(--?[a-z0-9-]*(?:password|passwd|passphrase|secret|token|api-?key))\s+("[^"]*"|'[^']*'|[^\s"'-]\S*)`), "$1$2 [secret]"},
	// a login in an address: https://name:password@host
	{regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://[^\s/:@]*):[^\s/@]+@`), "$1:[secret]@"},
	// curl -u name:password, and the password stuck to -p that the MySQL
	// tools take. Elsewhere -u and -p mean other things.
	{regexp.MustCompile(`(\bcurl\b[^|;\n]*?\s(?:-u|--user)[\s=]*["']?[^\s:"']+):("[^"]*"|[^\s"']+)`), "$1:[secret]"},
	{regexp.MustCompile(`(\b(?:mysql|mariadb)[a-z-]*\b[^|;\n]*?\s-p)("[^"]*"|'[^']*'|[^\s"']+)`), "$1[secret]"},
	{regexp.MustCompile(`(\b(?:sshpass\b[^|;\n]*?\s-p|redis-cli\b[^|;\n]*?\s-a)\s*)("[^"]*"|'[^']*'|[^\s"']+)`), "$1[secret]"},
	// what chpasswd is fed: name:password
	{regexp.MustCompile(`("[^"]*"|'[^']*'|[^\s"'|]+)(\s*\|\s*(?:sudo\s+(?:-\S+\s+)*)?(?:/\S*/)?chpasswd\b)`), "[secret]$2"},
	{regexp.MustCompile(`(\bchpasswd\b[^|;\n]*?<<<\s*)("[^"]*"|'[^']*'|[^\s"']+)`), "$1[secret]"},
	{regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`), "[private key]"},
	{regexp.MustCompile(`\bAGE-SECRET-KEY-[A-Z0-9]+`), "[secret]"},
	{regexp.MustCompile(`\btskey-[A-Za-z0-9-]+`), "[secret]"},
	{regexp.MustCompile(`\bxai-[A-Za-z0-9]{20,}`), "[secret]"},
	{regexp.MustCompile(`\b(?:sk|pk|rk)-[A-Za-z0-9_-]{20,}`), "[secret]"},
	{regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr|github_pat|glpat|xox[abprs])[-_][A-Za-z0-9_-]{16,}`), "[secret]"},
	{regexp.MustCompile(`\bAKIA[A-Z0-9]{16}\b`), "[secret]"},
}

// The rest masks what identifies the server or could be a secret of a
// shape not known above.
var wide = []rule{
	// long opaque tokens (hex or base64-ish, 32+ chars)
	{regexp.MustCompile(`\b[A-Fa-f0-9]{32,}\b`), "[token]"},
	{regexp.MustCompile(`\b[A-Za-z0-9+/_-]{40,}={0,2}`), "[token]"},
	// e-mail addresses
	{regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`), "[email]"},
	// MAC addresses
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`), "[mac]"},
	// IPv4, optionally with port or prefix
	{regexp.MustCompile(`\b(?:25[0-5]|2[0-4]\d|1?\d?\d)(?:\.(?:25[0-5]|2[0-4]\d|1?\d?\d)){3}(?:/\d{1,2}|:\d{1,5})?\b`), "[ip]"},
	// IPv6 (at least three groups with colons, to leave times like 18:08 alone)
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{1,4}:){2,7}(?::|[0-9a-f]{1,4})(?:/\d{1,3})?|(?i)\b(?:[0-9a-f]{1,4}:){1,6}:(?:/\d{1,3})?`), "[ip]"},
	// absolute paths
	{regexp.MustCompile(`(?:^|[\s"'(=])(/(?:[\w.@+-]+/)*[\w.@+-]+/?)`), " [path]"},
	// tailnet names
	{regexp.MustCompile(`\b[\w-]+\.[\w-]+\.ts\.net\b`), "[tailnet-host]"},
}

// String masks secrets, addresses and paths in s.
func String(s string) string {
	s = Secrets(s)
	for _, r := range wide {
		s = r.re.ReplaceAllString(s, r.with)
	}
	return s
}

// Secrets masks only what is a secret by its shape or its name: keys,
// tokens, passwords and private keys. Addresses, paths and long strings
// such as commit hashes are left as written. It is for what a person types
// into the chat, and for server data sent to a model on their own network.
func Secrets(s string) string {
	for _, r := range rules {
		s = r.re.ReplaceAllString(s, r.with)
	}
	return s
}
