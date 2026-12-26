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
	if err := onlyKeys(m, where, "name", "image", "commands", "env", "secrets", "root", "privileged", "always", "allow_failure", "matrix", "services", "timeout", "retries"); err != nil {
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
		if *f.to, err = readBool(where, f.key, m[f.key]); err != nil {
			return Step{}, err
		}
	}
	if st.Env, err = readEnv(where, m["env"]); err != nil {
		return Step{}, err
	}
	if st.Services, err = readServices(where, m["services"]); err != nil {
		return Step{}, err
	}
	if t, ok := m["timeout"]; ok {
		s, _ := t.(string)
		if st.Minutes, err = parseMinutes(s); err != nil || st.Minutes < 1 {
			return Step{}, fmt.Errorf("%s: timeout: write whole minutes or hours, such as 10m or 1h", where)
		}
	}
	if t, ok := m["retries"]; ok {
		s, _ := t.(string)
		if st.Retries, err = strconv.Atoi(s); err != nil {
			return Step{}, fmt.Errorf("%s: retries: a number from 0 to %d", where, MaxRetries)
		}
	}
	return st, nil
}

func readBool(where, key string, v any) (bool, error) {
	switch v {
	case nil, "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, fmt.Errorf("%s: %s: true or false", where, key)
}

func readEnv(where string, e any) (map[string]string, error) {
	if e == nil {
		return nil, nil
	}
	em, ok := e.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s: env: write NAME: value, one per line", where)
	}
	env := map[string]string{}
	for k, v := range em {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s: env %s: write the value as text", where, k)
		}
		env[k] = s
	}
	return env, nil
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
