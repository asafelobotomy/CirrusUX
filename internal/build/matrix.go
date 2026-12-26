package build

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// A matrix runs one step several times, once for each combination of the
// values it lists. It is written out into ordinary steps when the file is
// read, so nothing after that knows about matrices except by Step.Group.

// MaxMatrix is how many steps one matrix may make.
const MaxMatrix = 25

var notInName = regexp.MustCompile(`[^a-z0-9._-]+`)

const matrixHelp = "matrix: write each variable with a list of its values, one per line"

// expandMatrix returns the steps raw stands for: itself, or one for each
// combination when it has a matrix. group is the name the step was
// written with, "" without a matrix.
func expandMatrix(i int, raw any) (steps []any, group string, err error) {
	m, ok := raw.(map[string]any)
	if !ok || m["matrix"] == nil {
		if ok {
			delete(m, "matrix")
		}
		return []any{raw}, "", nil
	}
	where := fmt.Sprintf("step %d", i+1)
	name, _ := m["name"].(string)
	if !stepNameRe.MatchString(name) {
		return nil, "", fmt.Errorf("%s: name: lower-case letters, digits, . _ and -, up to 40", where)
	}
	where = "step " + name
	vars, ok := m["matrix"].(map[string]any)
	if !ok || len(vars) == 0 {
		return nil, "", fmt.Errorf("%s: %s", where, matrixHelp)
	}
	env, ok := m["env"].(map[string]any)
	if !ok && m["env"] != nil {
		return nil, "", fmt.Errorf("%s: env: write NAME: value, one per line", where)
	}
	combos := []map[string]string{{}}
	names := slices.Sorted(maps.Keys(vars))
	for _, k := range names {
		if !envKeyRe.MatchString(k) || ReservedName(k) {
			return nil, "", fmt.Errorf("%s: matrix: %q can't be a variable's name", where, k)
		}
		if _, clash := env[k]; clash {
			return nil, "", fmt.Errorf("%s: %s is both an env: value and in the matrix", where, k)
		}
		values, err := textList(vars[k], where+": "+matrixHelp)
		if err != nil {
			return nil, "", err
		}
		if len(values) == 0 {
			return nil, "", fmt.Errorf("%s: %s", where, matrixHelp)
		}
		var next []map[string]string
		for _, c := range combos {
			for _, v := range values {
				if len(next) == MaxMatrix {
					return nil, "", fmt.Errorf("%s: matrix: it makes more than %d steps", where, MaxMatrix)
				}
				c2 := maps.Clone(c)
				c2[k] = v
				next = append(next, c2)
			}
		}
		combos = next
	}
	seen := map[string]bool{}
	for n, c := range combos {
		step := maps.Clone(m)
		delete(step, "matrix")
		stepEnv := map[string]any{}
		maps.Copy(stepEnv, env)
		full := name
		for _, k := range names {
			stepEnv[k] = c[k]
			full += "-" + strings.Trim(notInName.ReplaceAllString(strings.ToLower(c[k]), "-"), "-.")
		}
		if !stepNameRe.MatchString(full) || seen[full] {
			full = fmt.Sprintf("%s-%d", name, n+1) // too long, or two values that look alike
		}
		seen[full] = true
		step["name"], step["env"] = full, stepEnv
		step["image"] = fillIn(m["image"], c)
		if list, ok := m["services"].([]any); ok {
			step["services"] = fillServices(list, c)
		}
		steps = append(steps, step)
	}
	return steps, name, nil
}

// fillIn puts a combination's values in an image's name: golang:{GO}.
func fillIn(v any, c map[string]string) any {
	s, ok := v.(string)
	if !ok {
		return v
	}
	for k, x := range c {
		s = strings.ReplaceAll(s, "{"+k+"}", x)
	}
	return s
}

func fillServices(list []any, c map[string]string) []any {
	out := make([]any, len(list))
	for i, x := range list {
		out[i] = x
		if m, ok := x.(map[string]any); ok {
			m = maps.Clone(m)
			m["image"] = fillIn(m["image"], c)
			out[i] = m
		}
	}
	return out
}
