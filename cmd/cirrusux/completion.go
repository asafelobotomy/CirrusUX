package main

import (
	"slices"
	"strings"
)

// Completing commands with Tab. The shell asks `cirrusux complete`, which
// knows the commands and asks no server.

var shells = map[string]string{
	"bash": `_cirrusux() {
	local IFS=$'\n'
	COMPREPLY=($(cirrusux complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null))
	[ ${#COMPREPLY[@]} -gt 0 ] || compopt -o default
}
complete -F _cirrusux cirrusux
`,
	"zsh": `#compdef cirrusux
_cirrusux() {
	local -a found
	found=(${(f)"$(cirrusux complete "${(@)words[2,CURRENT]}" 2>/dev/null)"})
	if (( ${#found} )); then compadd -a found; else _files; fi
}
if [ "$funcstack[1]" = _cirrusux ]; then _cirrusux "$@"; else compdef _cirrusux cirrusux; fi
`,
	"fish": `complete -c cirrusux -f -n 'test -n "$(__cirrusux_complete)"' -a '(__cirrusux_complete)'
function __cirrusux_complete
	set -l words (commandline -opc) (commandline -ct)
	cirrusux complete $words[2..-1] 2>/dev/null
end
`,
}

func completion(t *tool, args []string) error {
	if len(args) != 1 || shells[args[0]] == "" {
		return usagef("use it as: cirrusux completion bash|zsh|fish")
	}
	_, err := t.out.Write([]byte(shells[args[0]]))
	return err
}

// complete prints what the last word of a command line can become, a line
// each. Nothing means that the shell should offer files.
func complete(t *tool, words []string) error {
	last := ""
	if n := len(words); n > 0 {
		words, last = words[:n-1], words[n-1]
	}
	var plain []string // what isn't a flag or its value
	for i := 0; i < len(words); i++ {
		if name, isFlag := strings.CutPrefix(words[i], "--"); isFlag {
			if flagTakes[name] != "" {
				if i++; i >= len(words) {
					return nil // the word is this flag's value
				}
			}
		} else if !strings.HasPrefix(words[i], "-") {
			plain = append(plain, words[i])
		}
	}
	var can []string
	i := -1
	if len(plain) > 0 {
		i = slices.IndexFunc(commands, func(c command) bool { return c.name == plain[0] })
	}
	switch {
	case strings.HasPrefix(last, "-"):
		names := everyFlag
		if i >= 0 {
			names = append(slices.Clone(commands[i].flags), everyFlag...)
		}
		for _, n := range names {
			can = append(can, "--"+n)
		}
	case len(plain) == 0 || len(plain) == 1 && plain[0] == "help":
		for _, c := range commands {
			can = append(can, c.name)
		}
	case len(plain) == 1 && i >= 0:
		can = strings.Fields(commands[i].does)
	}
	for _, w := range can {
		if strings.HasPrefix(w, last) {
			t.print(w + "\n")
		}
	}
	return nil
}
