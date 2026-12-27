package main

import (
	"fmt"

	"cirrusux/internal/version"
)

type command struct {
	name, args, about string
	// does are the words that can follow the name, for completing them.
	does  string
	flags []string // the flags it takes besides everyFlag
	run   func(t *tool, args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"login", "ADDRESS", "Sign in to a server through the browser", "", []string{"name", "key", "fingerprint"}, login},
		{"logout", "", "Sign out, and remove this computer's key", "", nil, logout},
		{"servers", "[use NAME]", "List your servers, or choose the usual one", "use", nil, servers},
		{"status", "", "Show how the server is doing", "", nil, status},
		{"apps", "[start|stop|restart NAME]", "List the apps' containers, or act on one", "start stop restart", nil, apps},
		{"backup", "[run]", "Show the backups, or start one", "run", []string{"wait"}, backup},
		{"wake", "", "Wake the server", "", []string{"wait"}, wake},
		{"sleep", "", "Put the server to sleep", "", nil, sleepNow},
		{"awake", "30|120|forever|off", "Keep the server awake, in minutes", "30 120 forever off", nil, awake},
		{"logs", "NAME", "Show an app's recent log", "", []string{"lines"}, logs},
		{"activity", "", "Show what was changed lately", "", []string{"limit"}, activity},
		{"files", "[PATH|get PATH|put FILE… PATH|folder PATH|move PATH TO|delete PATH|deleted|restore ID]", "The server's drives, folders and files", "get put folder move delete deleted restore", []string{"output"}, filesCmd},
		{"store", "[show APP|install APP [NAME=VALUE…]|change APP NAME=VALUE…|remove APP|check|sources]", "The apps in CirrusStore", "show install change remove check sources", []string{"wait"}, storeCmd},
		{"updates", "[check|install WHAT…|back WHAT]", "Updates for apps, the system and CirrusUX", "check install back", []string{"wait", "old-data"}, updates},
		{"network", "[dns SERVER…|dns off|tailscale NAME=on|off…|keep|undo]", "The server's network, and its DNS", "dns tailscale keep undo", []string{"search"}, network},
		{"models", "[find|add KIND [ADDRESS]|remove NAME|test NAME|use MODEL|download MODEL]", "The language models that Chat can use", "find add remove test use download", []string{"name", "key", "model", "from", "mine"}, models},
		{"ask", "TEXT|-", "Ask a language model, or send it what is on standard input", "", []string{"model", "from", "chat"}, ask},
		{"chats", "[show|delete ID]", "Your saved conversations", "show delete", nil, chats},
		{"repos", "[create NAME|clone NAME [FOLDER]]", "List the Git repositories, make one or clone one", "create clone", nil, repos},
		{"pr", "[create|show N|merge N|close N|reopen N|comment N TEXT]", "Pull requests", "create show merge close reopen comment", []string{"repo", "all", "title", "body", "base", "head", "method", "after-builds"}, pr},
		{"builds", "[run|show|log|again|cancel|files] [BUILD]", "Builds; without BUILD, the newest", "run show log again cancel files", []string{"repo", "all", "ref", "pipeline", "wait", "follow", "output"}, builds},
		{"releases", "[create|show|upload|download|publish|delete] TAG [FILE…]", "Releases and their files", "create show upload download publish delete", []string{"repo", "ref", "title", "notes", "draft", "output"}, releases},
		{"secrets", "[set NAME|remove NAME]", "Values a repository's builds can use", "set remove", []string{"repo"}, secrets},
		{"git", "setup|remove", "Let git sign in with this tool", "setup remove", nil, git},
		{"actions", "[ACTION]", "List every action, or explain one", "", nil, actions},
		{"do", "ACTION [NAME=VALUE…]", "Take any action by name", "", nil, do},
		{"api", "[METHOD] PATH", "Call any of the panel's addresses", "", []string{"data"}, apiCall},
		{"completion", "bash|zsh|fish", "Print what lets a shell complete commands with Tab", "bash zsh fish", nil, completion},
		{"version", "", "Show the version", "", nil, func(t *tool, _ []string) error {
			fmt.Fprintln(t.out, "cirrusux", version.String())
			return nil
		}},
	}
}
