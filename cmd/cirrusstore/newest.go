package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"time"

	"cirrusux/internal/registry"
)

// newest asks each definition's registry for the releases after its pin,
// by the rule the panel's own update check uses: the pinned tag's shape,
// no pre-releases, one major version at a time. It prints the steps and
// the last one's digest. With -write it puts that tag and digest in the
// file; nothing is signed, and the new version still has to be tried.
func newest(args []string) error {
	fs := flag.NewFlagSet("newest", flag.ExitOnError)
	write := fs.Bool("write", false, "put the newest tag and its digest in each file")
	next := fs.Bool("next", false, "stop at the first step, not the last")
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("newest: name at least one definition")
	}
	c := &registry.Client{}
	failed := 0
	for _, path := range fs.Args() {
		line, err := newestOf(c, path, *write, *next)
		if err != nil {
			failed++
			line = "couldn't ask: " + err.Error()
		}
		fmt.Printf("%s: %s\n", path, line)
	}
	if failed > 0 {
		return fmt.Errorf("newest: %d definition(s) couldn't be checked", failed)
	}
	return nil
}

var (
	tagLine    = regexp.MustCompile(`(?m)^(\s*"tag":\s*")[^"]*(")`)
	digestLine = regexp.MustCompile(`(?m)^(\s*"digest":\s*")[^"]*(")`)
)

func newestOf(c *registry.Client, path string, write, firstOnly bool) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var def struct{ Image, Tag, Digest string }
	if err := json.Unmarshal(b, &def); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tags, err := c.Tags(ctx, def.Image)
	if err != nil {
		return "", err
	}
	steps := []string{def.Tag}
	for {
		n := registry.Newest(steps[len(steps)-1], tags)
		if n == "" {
			break
		}
		steps = append(steps, n)
		if firstOnly {
			break
		}
	}
	last := steps[len(steps)-1]
	digest, err := c.Digest(ctx, def.Image, last)
	if err != nil {
		return "", err
	}
	if len(steps) == 1 {
		if digest != def.Digest {
			return fmt.Sprintf("%s is the newest, but its image changed: %s", def.Tag, digest), nil
		}
		return def.Tag + " is the newest", nil
	}
	line := ""
	for i, s := range steps {
		if i > 0 {
			line += " -> "
		}
		line += s
	}
	line += " " + digest
	if !write {
		return line, nil
	}
	if len(tagLine.FindAll(b, -1)) != 1 || len(digestLine.FindAll(b, -1)) != 1 {
		return "", errors.New("it needs one \"tag\" line and one \"digest\" line to write to")
	}
	b = tagLine.ReplaceAll(b, []byte("${1}"+last+"${2}"))
	b = digestLine.ReplaceAll(b, []byte("${1}"+digest+"${2}"))
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return line + " (written)", nil
}
