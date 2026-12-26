package main

import "strings"

// flags are those given: a switch's value is "yes".
type flags map[string]string

func (f flags) on(name string) bool { return f[name] != "" }

// everyFlag are the flags that every command takes.
var everyFlag = []string{"json", "yes", "confirm", "no-input", "server", "help"}

var flagAbout = map[string]string{
	"json":         "Print JSON, for scripts",
	"yes":          "Don't ask before a change",
	"confirm":      "Confirm a change that can't be undone, by its name",
	"no-input":     "Never ask anything: fail instead",
	"server":       "Use this server instead of the usual one",
	"help":         "Explain the command",
	"version":      "Show the version",
	"name":         "What to call this computer in the panel",
	"key":          "Read a key from standard input",
	"fingerprint":  "Accept the certificate with this fingerprint",
	"in-file":      "Keep the key in the settings file, not in the password store",
	"wait":         "Wait until it is finished",
	"lines":        "How many lines, up to 1000",
	"limit":        "How many entries, up to 1000",
	"data":         "Send this file, or - for standard input",
	"repo":         "The repository, instead of the one this folder is a clone of",
	"all":          "Show closed pull requests, or every repository's builds",
	"title":        "Its title",
	"body":         "What it is about",
	"base":         "The branch it goes into, instead of the default one",
	"head":         "The branch it brings, instead of the one checked out",
	"method":       "How to merge: merge, squash or forward",
	"after-builds": "Merge once its builds have passed",
	"ref":          "The branch, tag or commit, instead of the default branch",
	"pipeline":     "Run .cirrus/NAME.yml instead of .cirrus/build.yml",
	"follow":       "Go on showing it until the build ends",
	"output":       "Save it as this file, or - for standard output",
	"notes":        "Take the notes from this file, or - for standard input",
	"search":       "Search domains, with commas between them",
	"model":        "The model; with models add, those to offer, with commas between them",
	"from":         "The connection that has the model, by its name",
	"mine":         "The model server is yours, on your own network",
	"chat":         "Go on with this conversation, or with last",
	"draft":        "Make a draft, which only you see",
}

// flagTakes are the flags with a value, and what stands for it in the help.
var flagTakes = map[string]string{"confirm": "NAME", "server": "NAME", "name": "NAME", "fingerprint": "SHA256", "lines": "N", "limit": "N", "data": "FILE",
	"repo": "NAME", "title": "TEXT", "body": "TEXT", "base": "BRANCH", "head": "BRANCH", "method": "HOW", "ref": "REF", "pipeline": "NAME", "output": "FILE", "notes": "FILE",
	"search": "DOMAINS", "model": "NAME", "from": "NAME", "chat": "ID"}

func flagForm(name string) string {
	if v := flagTakes[name]; v != "" {
		return "--" + name + " " + v
	}
	return "--" + name
}

var shortFlags = map[string]string{"-y": "--yes", "-h": "--help"}

// parseFlags takes the flags out of a command line, wherever they stand.
// After -- everything is an argument.
func parseFlags(args []string) ([]string, flags, error) {
	f := flags{}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(rest, args[i+1:]...), f, nil
		}
		if long := shortFlags[a]; long != "" {
			a = long
		}
		if len(a) < 2 || a[0] != '-' {
			rest = append(rest, a)
			continue
		}
		name, value, given := strings.Cut(strings.TrimPrefix(a, "--"), "=")
		if !strings.HasPrefix(a, "--") || flagAbout[name] == "" {
			return nil, nil, usagef("there is no flag %s", a)
		}
		switch takes := flagTakes[name] != ""; {
		case !takes && given:
			return nil, nil, usagef("--%s takes no value", name)
		case !takes:
			value = "yes"
		case !given:
			if i++; i >= len(args) {
				return nil, nil, usagef("--%s needs a value", name)
			}
			value = args[i]
		}
		if value == "" {
			return nil, nil, usagef("--%s needs a value", name)
		}
		f[name] = value
	}
	return rest, f, nil
}
