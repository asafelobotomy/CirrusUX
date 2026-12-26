package build

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Reading a pipeline file's parts; Parse (pipeline.go) puts them together.

func readStep(i int, raw any) (Step, error) {
	where := fmt.Sprintf("step %d", i+1)
	m, ok := raw.(map[string]any)
	if !ok {
		return Step{}, fmt.Errorf("%s: write name:, image: and commands:", where)
	}
	if n, ok := m["name"].(string); ok {
		where = "step " + n
	}
	if err := onlyKeys(m, where, "name", "image", "commands", "env", "secrets", "root", "privileged", "always", "allow_failure"); err != nil {
		return Step{}, err
	}
	var st Step
	for _, f := range []struct {
		key string
		to  *string
	}{{"name", &st.Name}, {"image", &st.Image}} {
		s, ok := m[f.key].(string)
		if !ok {
			return Step{}, fmt.Errorf("%s: %s: is needed, as text", where, f.key)
		}
		*f.to = s
	}
	switch c := m["commands"].(type) {
	case []any:
		for j, x := range c {
			s, ok := x.(string)
			if !ok {
				return Step{}, fmt.Errorf("%s: command %d isn't a line of text; put it in quotes if it holds \": \"", where, j+1)
			}
			st.Commands = append(st.Commands, s)
		}
	case string:
		st.Commands = []string{c}
	default:
		return Step{}, fmt.Errorf("%s: commands: is needed, as a list", where)
	}
	var err error
	if st.Secrets, err = textList(m["secrets"], where+": secrets: write a list of names such as DEPLOY_TOKEN, one per line"); err != nil {
		return Step{}, err
	}
	for _, f := range []struct {
		key string
		to  *bool
	}{{"root", &st.Root}, {"privileged", &st.Privileged}, {"always", &st.Always}, {"allow_failure", &st.AllowFailure}} {
		switch m[f.key] {
		case nil, "false":
		case "true":
			*f.to = true
		default:
			return Step{}, fmt.Errorf("%s: %s: true or false", where, f.key)
		}
	}
	if e, ok := m["env"]; ok && e != nil {
		em, ok := e.(map[string]any)
		if !ok {
			return Step{}, fmt.Errorf("%s: env: write NAME: value, one per line", where)
		}
		st.Env = map[string]string{}
		for k, v := range em {
			s, ok := v.(string)
			if !ok {
				return Step{}, fmt.Errorf("%s: env %s: write the value as text", where, k)
			}
			st.Env[k] = s
		}
	}
	return st, nil
}

// textList reads an optional list of plain text values.
func textList(v any, problem string) ([]string, error) {
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New(problem)
	}
	var out []string
	for _, x := range list {
		s, ok := x.(string)
		if !ok {
			return nil, errors.New(problem)
		}
		out = append(out, s)
	}
	return out, nil
}

func onlyKeys(m map[string]any, where string, allowed ...string) error {
	var bad []string
	for k := range m {
		if !slices.Contains(allowed, k) {
			bad = append(bad, k)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%s: unknown setting %q (known: %s)", where, bad[0], strings.Join(allowed, ", "))
	}
	return nil
}

func parseMinutes(s string) (int, error) {
	d, err := time.ParseDuration(s)
	if err != nil || d%time.Minute != 0 {
		if n, err2 := strconv.Atoi(s); err2 == nil {
			d, err = time.Duration(n)*time.Minute, nil
		} else {
			return 0, fmt.Errorf("timeout: write whole minutes or hours, such as 30m or 2h")
		}
	}
	return int(d / time.Minute), nil
}
