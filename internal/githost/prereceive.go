package githost

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The pre-receive hook. git runs it once per push, in the repository,
// before any branch moves and while the new objects are still set apart;
// what it prints reaches the person pushing, and a non-zero exit refuses
// the whole push. It runs as its own short program (the gateway's, called
// as "git-hook pre-receive"), so it asks git for everything.

// secretKinds are the keys and tokens looked for: only shapes that are
// hardly ever anything else, since a false alarm stops a push.
var secretKinds = []struct {
	name string
	re   *regexp.Regexp
}{
	{"a private key", regexp.MustCompile(`-----BEGIN (RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY( BLOCK)?-----`)},
	{"an AWS access key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"a GitHub token", regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{60,})\b`)},
	{"a GitLab token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`)},
	{"a Slack token", regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{20,}`)},
	{"a Stripe live key", regexp.MustCompile(`\b[sr]k_live_[A-Za-z0-9]{24,}\b`)},
	{"a Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"an Anthropic API key", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{40,}`)},
	{"an OpenAI API key", regexp.MustCompile(`\bsk-(proj|svcacct|admin)-[A-Za-z0-9_-]{40,}`)},
	{"an npm token", regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}\b`)},
	{"a CirrusUX access token", regexp.MustCompile(`\bcxg_[A-Za-z0-9_-]{40,}`)},
}

// FindSecret names the kind of secret a line holds, or "".
func FindSecret(line []byte) string {
	for _, k := range secretKinds {
		if k.re.Match(line) {
			return k.name
		}
	}
	return ""
}

const (
	hookObjects  = 200_000  // new objects looked at, at most
	hookScanned  = 64 << 20 // bytes of new files read for secrets, at most
	hookFindings = 20
	hookTime     = 2 * time.Minute
)

// RunHook is the hook program: it answers the process's exit code.
func RunHook(name string) int {
	if name != hookName {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), hookTime)
	defer cancel()
	return preReceive(ctx, "git", os.Stdin, os.Stderr, os.Getenv)
}

type newFile struct {
	sha, path string
	size      int64
}

// preReceive checks the push described on in ("old new ref" lines). It
// lets the push through when it can't do its work: a check that fails by
// itself must not lock the owner out of their repository.
func preReceive(ctx context.Context, git string, in io.Reader, out io.Writer, env func(string) string) int {
	var news []string
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) == 3 && strings.Trim(f[1], "0") != "" && !strings.HasPrefix(f[2], "refs/cirrus/") {
			news = append(news, f[1])
		}
	}
	if len(news) == 0 {
		return 0
	}
	run := func(stdin io.Reader, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, git, args...)
		cmd.Stdin = stdin
		lw := &limitWriter{n: hookScanned + 16<<20}
		cmd.Stdout = lw
		err := cmd.Run()
		return lw.buf.Bytes(), err
	}
	rules := readPushRules(func(key string) string {
		v, _ := run(nil, "config", "--default", "", "--get", key)
		return strings.TrimSpace(string(v))
	})
	allow := false
	if n, _ := strconv.Atoi(env("GIT_PUSH_OPTION_COUNT")); n > 0 {
		for i := 0; i < n && i < 50; i++ {
			allow = allow || env("GIT_PUSH_OPTION_"+strconv.Itoa(i)) == allowSecrets
		}
	}
	scan := rules.Secrets && !allow
	if !scan && rules.MaxFileMB == 0 && len(rules.Blocked) == 0 {
		return 0
	}
	skip := func(why string, err error) int {
		fmt.Fprintf(out, "CirrusUX: the push rules couldn't be checked (%s: %v), so this push wasn't checked.\n", why, err)
		return 0
	}
	// Everything the push brings that no branch or tag here has yet.
	listed, err := run(nil, append(append([]string{"rev-list", "--objects"}, news...), "--not", "--all")...)
	if err != nil {
		return skip("listing what is new", err)
	}
	var ask bytes.Buffer
	paths := map[string]string{}
	count := 0
	for _, line := range strings.Split(string(listed), "\n") {
		sha, p, ok := strings.Cut(line, " ")
		if !ok || p == "" || count >= hookObjects {
			continue
		}
		if _, seen := paths[sha]; !seen {
			paths[sha] = p
			ask.WriteString(sha + "\n")
			count++
		}
	}
	if count == 0 {
		return 0
	}
	sizes, err := run(&ask, "cat-file", "--batch-check=%(objectname) %(objecttype) %(objectsize)")
	if err != nil {
		return skip("sizing what is new", err)
	}
	var files []newFile
	for _, line := range strings.Split(string(sizes), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] == "blob" {
			n, _ := strconv.ParseInt(f[2], 10, 64)
			files = append(files, newFile{sha: f[0], path: paths[f[0]], size: n})
		}
	}
	var found []string
	add := func(format string, a ...any) {
		if len(found) < hookFindings {
			found = append(found, fmt.Sprintf(format, a...))
		}
	}
	code := Code("")
	note := func(c Code) {
		if code == "" {
			code = c
		}
	}
	var read bytes.Buffer
	var toScan []newFile
	var total int64
	for _, f := range files {
		base := path.Base(f.path)
		blocked := false
		for _, b := range rules.Blocked {
			if ok, _ := path.Match(b, base); ok {
				add("%s: files named %s aren't taken here", f.path, b)
				note(CodePushBlocked)
				blocked = true
				break
			}
		}
		if rules.MaxFileMB > 0 && f.size > int64(rules.MaxFileMB)<<20 {
			add("%s: %s, and the largest file taken here is %d MiB", f.path, overSize(f.size, rules.MaxFileMB), rules.MaxFileMB)
			note(CodePushFileSize)
		}
		if scan && !blocked && f.size > 0 && f.size <= secretBlobCap && total+f.size <= hookScanned {
			total += f.size
			toScan = append(toScan, f)
			read.WriteString(f.sha + "\n")
		}
	}
	secrets := 0
	if len(toScan) > 0 {
		raw, err := run(&read, "cat-file", "--batch")
		if err != nil {
			return skip("reading what is new", err)
		}
		for _, f := range toScan {
			// "<sha> blob <size>\n<contents>\n"
			nl := bytes.IndexByte(raw, '\n')
			if nl < 0 || int64(len(raw)) < int64(nl)+1+f.size+1 {
				break
			}
			body := raw[nl+1 : int64(nl)+1+f.size]
			raw = raw[int64(nl)+1+f.size+1:]
			if bytes.IndexByte(body[:min(len(body), 8000)], 0) >= 0 {
				continue // not text
			}
			for i, line := range bytes.Split(body, []byte{'\n'}) {
				if kind := FindSecret(line); kind != "" {
					add("%s line %d: looks like %s", f.path, i+1, kind)
					note(CodePushSecret)
					secrets++
					break // one line per file says enough
				}
			}
		}
	}
	if len(found) == 0 {
		return 0
	}
	fmt.Fprintf(out, "\nCirrusUX refused this push (%s):\n", code)
	for _, f := range found {
		fmt.Fprintf(out, "  %s\n", f)
	}
	if len(found) == hookFindings {
		fmt.Fprintln(out, "  and perhaps more")
	}
	if secrets > 0 {
		fmt.Fprintf(out, "\nA secret that was pushed should be treated as known to others. Take it out of the\ncommits (git commit --amend, or git rebase), then push again. If it is not a\nsecret, push it with: git push -o %s\n", allowSecrets)
	}
	fmt.Fprintln(out, "The rules are in the repository's Settings, under Push rules.")
	return 1
}
