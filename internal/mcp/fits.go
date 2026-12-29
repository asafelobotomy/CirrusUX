package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// fits says which argument is wrong when a call names one the tool doesn't
// have, or leaves out one it needs, so a model can put it right. The rest
// of the schema (types, values) is the tool's own to check.
func fits(t Tool, args json.RawMessage) error {
	props, _ := t.Params["properties"].(map[string]any)
	var got map[string]json.RawMessage
	if t.Params == nil || json.Unmarshal(args, &got) != nil {
		return nil // the tool says what it makes of them
	}
	takes := "It takes no arguments."
	if len(props) > 0 {
		takes = "It takes: " + strings.Join(slices.Sorted(maps.Keys(props)), ", ") + "."
	}
	if more, said := t.Params["additionalProperties"].(bool); said && !more {
		for _, name := range slices.Sorted(maps.Keys(got)) {
			if _, ok := props[name]; !ok {
				return fmt.Errorf("%s has no argument %q. %s", t.Name, name, takes)
			}
		}
	}
	var required []string
	switch r := t.Params["required"].(type) {
	case []string:
		required = r
	case []any:
		for _, v := range r {
			if s, ok := v.(string); ok {
				required = append(required, s)
			}
		}
	}
	for _, name := range required {
		if _, ok := got[name]; !ok {
			return fmt.Errorf("%s needs the argument %q. %s", t.Name, name, takes)
		}
	}
	return nil
}
