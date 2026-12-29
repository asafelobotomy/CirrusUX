package githost

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Search looks for words in the files of repositories, as they are on each
// one's default branch, and in the files' names. It matches the words as
// typed, whatever their case; it is not a pattern.

// Match is one line of a file that holds the words. Line is 0 for a file
// whose name holds them.
type Match struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text,omitempty"`
}

// RepoMatches is what was found in one repository, at Commit.
type RepoMatches struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	// Branch is the default branch, which Commit was the tip of.
	Branch  string  `json:"branch,omitempty"`
	Matches []Match `json:"matches"`
	// More: the repository has more than are listed.
	More bool `json:"more,omitempty"`
}

// Found is what a search found.
type Found struct {
	Repos []RepoMatches `json:"repos"`
	// Partial: time ran out before every repository was read.
	Partial bool `json:"partial,omitempty"`
}

const (
	minQuery       = 2
	maxQuery       = 200
	searchTimeout  = 20 * time.Second
	repoMatches    = 40  // the most listed for one repository
	fileMatches    = 5   // the most lines listed for one file
	matchTextRunes = 240 // a longer line is cut
)

// Search looks in one repository, or in all of them when repo is "".
func (h *Host) Search(ctx context.Context, query, repo string) (Found, error) {
	query = strings.TrimSpace(query)
	if n := utf8.RuneCountInString(query); n < minQuery || n > maxQuery || strings.ContainsAny(query, "\n\r\x00") {
		return Found{}, Errf(CodeSetting, "Search for 2 to 200 characters, on one line")
	}
	names := []string{repo}
	if repo == "" {
		var err error
		if names, err = h.Names(); err != nil {
			return Found{}, err
		}
	} else if err := h.need(repo); err != nil {
		return Found{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	found := Found{Repos: []RepoMatches{}}
	for _, name := range names {
		if ctx.Err() != nil {
			found.Partial = true
			break
		}
		m, err := h.searchRepo(ctx, name, query)
		if err != nil {
			if ctx.Err() != nil {
				found.Partial = true
				break
			}
			if repo != "" {
				return found, err
			}
			continue // one unreadable repository doesn't end the search
		}
		if len(m.Matches) > 0 {
			found.Repos = append(found.Repos, m)
		}
	}
	return found, nil
}

func (h *Host) searchRepo(ctx context.Context, name, query string) (RepoMatches, error) {
	m := RepoMatches{Repo: name, Matches: []Match{}}
	sha, empty, err := h.resolve(ctx, name, "")
	if err != nil || empty {
		return m, err
	}
	m.Commit = sha
	p := h.path(name)
	if b, err := h.run(ctx, p, 4096, "symbolic-ref", "--short", "HEAD"); err == nil {
		m.Branch = strings.TrimSpace(string(b))
	}

	// Names first: a file called what was typed is likely what is wanted.
	names := &capWriter{n: 4 << 20}
	if err := h.exec(ctx, p, names, nil, "ls-tree", "-r", "--name-only", "-z", sha); err != nil {
		return m, err
	}
	low := strings.ToLower(query)
	for _, path := range strings.Split(names.buf.String(), "\x00") {
		if path == "" || !strings.Contains(strings.ToLower(path[strings.LastIndexByte(path, '/')+1:]), low) {
			continue
		}
		if len(m.Matches) == repoMatches/4 {
			m.More = true
			break
		}
		m.Matches = append(m.Matches, Match{Path: path})
	}

	// -I leaves binary files out; the commit comes last, after the words.
	out := &capWriter{n: 1 << 20}
	err = h.exec(ctx, p, out, nil, "grep", "-I", "-n", "-i", "--fixed-strings", "--null", "--no-color",
		"--max-count="+strconv.Itoa(fileMatches), "-e", query, sha, "--")
	var e *Error
	if err != nil && (!errors.As(err, &e) || e.Code != CodeGit) {
		return m, err // git stops with 1 when nothing matches: that is CodeGit, and no error here
	}
	m.More = m.More || out.over
	for _, line := range bytes.Split(out.buf.Bytes(), []byte{'\n'}) {
		// <commit>:<path> NUL <line> NUL <text>
		f := bytes.SplitN(line, []byte{0}, 3)
		if len(f) != 3 {
			continue
		}
		n, err := strconv.Atoi(string(f[1]))
		path, ok := strings.CutPrefix(string(f[0]), sha+":")
		if err != nil || !ok {
			continue
		}
		if len(m.Matches) == repoMatches {
			m.More = true
			break
		}
		m.Matches = append(m.Matches, Match{Path: path, Line: n, Text: cutRunes(strings.ToValidUTF8(string(f[2]), "\uFFFD"), matchTextRunes)})
	}
	return m, nil
}

func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Blame says, for a file at a ref, which commit last changed each line.

// BlameSpan is a run of lines that one commit wrote last.
type BlameSpan struct {
	SHA   string `json:"sha"`
	Lines int    `json:"lines"`
}

// BlameCommit is what the page shows of a commit beside its lines.
type BlameCommit struct {
	Author  string    `json:"author"`
	Time    time.Time `json:"time"`
	Subject string    `json:"subject"`
}

// Blame is a file's lines, top to bottom, as spans by commit.
type Blame struct {
	Path    string                 `json:"path"`
	Spans   []BlameSpan            `json:"spans"`
	Commits map[string]BlameCommit `json:"commits"`
}

// Blame works out who last changed each line of a text file up to 1 MiB.
func (h *Host) Blame(ctx context.Context, name, ref, path string) (Blame, error) {
	b, err := h.Blob(ctx, name, ref, path)
	if err != nil {
		return Blame{}, err
	}
	if b.Binary || b.TooLarge {
		return Blame{}, Errf(CodePath, "%s isn't text, or is too large to show line by line", b.Path)
	}
	ctx, cancel := context.WithTimeout(ctx, browseTimeout)
	defer cancel()
	sha, _, err := h.resolve(ctx, name, ref)
	if err != nil {
		return Blame{}, err
	}
	out, err := h.run(ctx, h.path(name), 16<<20, "blame", "--porcelain", sha, "--", b.Path)
	if err != nil {
		return Blame{}, err
	}
	return parseBlame(b.Path, out), nil
}

// parseBlame reads git blame --porcelain: a header line "<sha> <from>
// <to> [<count>]" for each line of the file, facts about a commit after
// its first header, and the line itself after a tab.
func parseBlame(path string, out []byte) Blame {
	bl := Blame{Path: path, Spans: []BlameSpan{}, Commits: map[string]BlameCommit{}}
	cur := ""
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "\t") {
			if n := len(bl.Spans); n > 0 && bl.Spans[n-1].SHA == cur {
				bl.Spans[n-1].Lines++
			} else if cur != "" {
				bl.Spans = append(bl.Spans, BlameSpan{SHA: cur, Lines: 1})
			}
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if isObjectID(key) {
			cur = key
			if _, ok := bl.Commits[cur]; !ok {
				bl.Commits[cur] = BlameCommit{}
			}
			continue
		}
		c := bl.Commits[cur]
		switch key {
		case "author":
			c.Author = val
		case "author-time":
			c.Time, _ = unixTime(val)
		case "summary":
			c.Subject = val
		default:
			continue
		}
		bl.Commits[cur] = c
	}
	return bl
}
