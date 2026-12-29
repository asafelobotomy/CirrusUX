// cirrusux is the command line tool: everything the panel does, but for
// changing who signs in, from a terminal or a script (docs/CLI.md). It
// talks only to the gateway, with a key of its own that the panel can
// cut off.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// What the exit code says.
const (
	exitFailed  = 1 // it was tried and went wrong
	exitUsage   = 2 // the command was wrong, or needs an answer nobody can give
	exitRefused = 3 // this key may not
	exitSignin  = 4 // there is no key, or it isn't accepted
	exitAsleep  = 5 // the server is asleep
)

// exitError is a failure with its own exit code.
type exitError struct {
	code int
	msg  string
}

func (e exitError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return exitError{exitUsage, fmt.Sprintf(format, a...)} }

// tool is one run, with what tests replace.
type tool struct {
	in       io.Reader
	out, err io.Writer
	getenv   func(string) string
	// asks: somebody is there to answer a question.
	asks bool
	// screen: what is printed goes to a terminal, not to a file or program.
	screen bool
	dir    string // where the settings are kept
	browse func(url string) error
	keys   keyStore // nil without a password store

	flags flags
}

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = ""
	}
	t := &tool{in: os.Stdin, out: os.Stdout, err: os.Stderr, getenv: os.Getenv, asks: isTerminal(os.Stdin) && isTerminal(os.Stderr), screen: isTerminal(os.Stdout), dir: dir, browse: openBrowser, keys: ownKeys()}
	os.Exit(t.main(os.Args[1:]))
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0 && f.Name() != os.DevNull
}

func (t *tool) main(args []string) int {
	err := t.run(args)
	if err == nil {
		return 0
	}
	fmt.Fprintln(t.err, "cirrusux:", clean(err.Error()))
	var e exitError
	if errors.As(err, &e) {
		return e.code
	}
	return exitFailed
}

func (t *tool) run(args []string) error {
	if len(args) > 0 && args[0] == "complete" {
		args = append([]string{"complete", "--"}, args[1:]...) // half a command line
	}
	rest, f, err := parseFlags(args)
	if err != nil {
		return err
	}
	t.flags = f
	if len(rest) > 0 && rest[0] == "help" {
		rest, f["help"] = rest[1:], "yes"
	}
	if len(rest) == 0 {
		if f.on("version") {
			rest = []string{"version"}
			delete(f, "version") // --version is the command itself, not a flag of it
		} else {
			t.help()
			if f.on("help") {
				return nil
			}
			return usagef("say what to do")
		}
	}
	switch rest[0] {
	case "git-credential":
		return gitCredential(t, rest[1:]) // git runs this, not a person
	case "complete":
		return complete(t, rest[1:]) // and shells this
	}
	i := slices.IndexFunc(commands, func(c command) bool { return c.name == rest[0] })
	if i < 0 {
		return usagef("there is no command %q. cirrusux help lists them", rest[0])
	}
	c := commands[i]
	if f.on("help") {
		fmt.Fprintf(t.out, "cirrusux %s\n\n%s.\n", strings.TrimSpace(c.name+" "+c.args), c.about)
		for _, name := range append(slices.Clone(c.flags), everyFlag...) {
			fmt.Fprintf(t.out, "  %-20s %s\n", flagForm(name), flagAbout[name])
		}
		return nil
	}
	for name := range f {
		if !slices.Contains(everyFlag, name) && !slices.Contains(c.flags, name) {
			return usagef("%s doesn't take --%s", c.name, name)
		}
	}
	return c.run(t, rest[1:])
}

func (t *tool) help() {
	fmt.Fprint(t.out, "cirrusux: your CirrusUX server from the command line\n\n")
	for _, c := range commands {
		use := c.name + " " + c.args
		if len(use) > 36 {
			use = c.name + " …"
		}
		fmt.Fprintf(t.out, "  %-37s %s\n", use, c.about)
	}
	fmt.Fprint(t.out, "\ncirrusux help COMMAND says more. The guide is docs/CLI.md.\n")
}
