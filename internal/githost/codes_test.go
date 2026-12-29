package githost

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// codeList is codes.json in its own order.
func codeList(t *testing.T) []CodeInfo {
	t.Helper()
	var list []CodeInfo
	if err := json.Unmarshal(codesJSON, &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestCodesAreComplete(t *testing.T) {
	kinds := []Kind{Invalid, SignIn, Denied, NotFound, Exists, Busy, TooLarge, Unavailable, Timeout, Failed, Internal}
	shape := regexp.MustCompile(`^CG-[1-9]\d\d$`)
	status := regexp.MustCompile(`^CG-[45]0\d$`)
	last := Code("")
	for _, c := range codeList(t) {
		if !shape.MatchString(string(c.Code)) || status.MatchString(string(c.Code)) {
			t.Errorf("%s: three digits, not like an HTTP status", c.Code)
		}
		if c.Code <= last {
			t.Errorf("%s comes after %s", c.Code, last)
		}
		last = c.Code
		if !slices.Contains(kinds, c.Kind) {
			t.Errorf("%s: unknown kind %q", c.Code, c.Kind)
		}
		if c.Title == "" || strings.HasSuffix(c.Title, ".") || !strings.HasSuffix(c.Cause, ".") || !strings.HasSuffix(c.Fix, ".") {
			t.Errorf("%s: a title without a full stop, a cause and a fix with one", c.Code)
		}
	}
	// Every code in codes.go is explained, and the other way round.
	src, err := os.ReadFile("codes.go")
	if err != nil {
		t.Fatal(err)
	}
	named := map[Code]bool{}
	for _, m := range regexp.MustCompile(`Code = "(CG-\d+)"`).FindAllStringSubmatch(string(src), -1) {
		if named[Code(m[1])] {
			t.Errorf("%s is named twice", m[1])
		}
		named[Code(m[1])] = true
		if codes[Code(m[1])].Title == "" {
			t.Errorf("%s isn't in codes.json", m[1])
		}
	}
	for c := range codes {
		if !named[c] {
			t.Errorf("%s has no name in codes.go", c)
		}
	}
}

const codesDoc = "../../docs/GIT-ERRORS.md"

// The list in docs/GIT-ERRORS.md is written from codes.json:
// UPDATE_DOCS=1 go test ./internal/githost -run TestCodesDoc
func TestCodesDoc(t *testing.T) {
	groups := map[byte]string{'1': "Signing in and tokens", '2': "Pushes", '3': "Repositories and what is in them",
		'4': "Importing and bringing in from GitHub", '5': "Copies and releases on GitHub", '6': "Builds", '7': "Pull requests", '9': "The server"}
	var b strings.Builder
	group := byte(0)
	for _, c := range codeList(t) {
		if g := c.Code[3]; g != group {
			group = g
			if groups[g] == "" {
				t.Fatalf("%s: its hundred has no heading", c.Code)
			}
			b.WriteString("\n## " + groups[g] + "\n")
		}
		b.WriteString("\n### " + string(c.Code) + ": " + c.Title + "\n\n" + c.Cause + "\n\n**What to do:** " + c.Fix + "\n")
	}
	doc, err := os.ReadFile(codesDoc)
	if err != nil {
		t.Fatal(err)
	}
	const mark = "<!-- The rest is written from internal/githost/codes.json. -->\n"
	head, rest, ok := strings.Cut(string(doc), mark)
	if !ok {
		t.Fatal("docs/GIT-ERRORS.md has lost the line its list starts after")
	}
	if rest == b.String() {
		return
	}
	if os.Getenv("UPDATE_DOCS") == "" {
		t.Fatal("docs/GIT-ERRORS.md is behind codes.json: UPDATE_DOCS=1 go test ./internal/githost -run TestCodesDoc")
	}
	if err := os.WriteFile(codesDoc, []byte(head+mark+b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportFailedCodes(t *testing.T) {
	for stderr, want := range map[string]Code{
		"fatal: could not read Username for 'https://github.com': terminal prompts disabled":                                 CodeImportSignIn,
		"fatal: Authentication failed for 'https://git.example.com/x.git/'":                                                  CodeImportSignIn,
		"fatal: unable to access 'https://git.example.com/x/': The requested URL returned error: 403":                        CodeImportSignIn,
		"fatal: repository 'https://git.example.com/x/' not found":                                                           CodeImportNoRepo,
		"fatal: https://example.com/x/info/refs not valid: is this a git repository?":                                        CodeImportNoRepo,
		"fatal: unable to access 'https://nope.example/': Could not resolve host: nope.example":                              CodeImportReach,
		"fatal: unable to access 'https://192.0.2.1/x/': server certificate verification failed. CAfile: none CRLfile: none": CodeImportCert,
		"fatal: unable to access 'https://x.example/': SSL certificate problem: self-signed certificate":                     CodeImportCert,
		"fatal: early EOF": CodeImport,
		"":                 CodeImport,
	} {
		if e := importFailed(stderr); e.Code != want {
			t.Errorf("%q: %s, want %s", stderr, e.Code, want)
		}
		if e := importFailed(stderr); strings.Contains(stderr, "could not read") && (strings.Contains(e.Msg, "fatal") || !strings.Contains(e.Msg, "token in the address")) {
			t.Errorf("%q: the message is git's own: %s", stderr, e.Msg)
		}
	}
}
