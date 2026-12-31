// Package validate holds the rules of the kind `candy` that its schema cannot say.
package validate

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/opencharly/spec/spec"
)

// supplied names the variables charly supplies, each with a value of the form it has (D-CANDYBOX-2).
var supplied = map[string]string{"HOME": "/home/user", "USER": "user", "UID": "1000", "GID": "1000", "ARCH": "amd64", "BUILD_ARCH": "x86_64"}

var variable = regexp.MustCompile(`\$\{([A-Z_][A-Z0-9_]*)\}`)

// Candy checks a candy or a box, and every candy inside it: it has substance (D-CANDYBOX-3), and its paths, env values and
// download URLs name variables it has (D-CANDYBOX-3).
func Candy(_ context.Context, node spec.ValidateInput) ([]string, error) {
	return candy("", node.Body), nil
}

// candy checks one candy. at leads from the candy of the call to it, and starts each diagnostic: whoever shows
// one already names the candy of the call.
func candy(at string, body map[string]any) []string {
	var broken []string
	substance := false
	for field := range body {
		substance = substance || field != "description" && field != "step" && field != "on"
	}
	if !substance {
		broken = append(broken, at+"has no substance: it needs content, `from`, `require` or an inner candy (D-CANDYBOX-3)")
	}
	broken = append(broken, variables(at, body)...)
	for _, field := range slices.Sorted(maps.Keys(body)) {
		// Of the mappings in a candy, only an inner candy has a text as its `description`.
		inner, _ := body[field].(map[string]any)
		if _, ok := inner["description"].(string); ok {
			broken = append(broken, candy(at+field+": ", inner)...)
		}
	}
	return broken
}

// variables checks the candy's own content, and what each key of its `os_override` replaces in it.
func variables(at string, body map[string]any) []string {
	v := variablesOf{own: maps.Clone(supplied), override: map[string]map[string]string{}}
	maps.Copy(v.own, texts(body["var"]))
	override := mapping(body["os_override"])
	keys := slices.Sorted(maps.Keys(override))
	for _, key := range keys {
		v.override[key] = texts(mapping(override[key])["var"])
	}
	broken := paths(at, "", body, v)
	for _, key := range keys {
		broken = append(broken, paths(at+"os_override."+key+": ", key, mapping(override[key]), v)...)
	}
	return broken
}

// variablesOf holds the values a candy's variables have: its own and the ones charly supplies, and the ones
// of each `os_override` key. A candy does not know which systems it is built on, nor which keys one system
// matches together, so a value is judged only where some system has it.
type variablesOf struct {
	own      map[string]string
	override map[string]map[string]string
}

// value is what a variable holds, and the `os_override` key that says so, empty for the candy's own.
type value struct{ key, text string }

// of answers the values name can have in a path written under key, and whether anything has the name.
func (v variablesOf) of(name, key string) ([]value, bool) {
	var there []value
	for _, k := range slices.Sorted(maps.Keys(v.override)) {
		if text, ok := v.override[k][name]; ok {
			there = append(there, value{k, text})
		}
	}
	text, own := v.own[name]
	known := own || len(there) > 0
	switch {
	case key == "": // the candy's own path: every system has it, whichever key it matches
		if own {
			there = append([]value{{"", text}}, there...)
		}
		return there, known
	case slices.ContainsFunc(there, func(t value) bool { return t.key == key }):
		return []value{{key, v.override[key][name]}}, known
	case len(there) == 0 && own:
		return []value{{"", text}}, known
	}
	return nil, known // another key has it, and only the system says whether both match
}

// paths checks the paths and the download URLs of the content written under key, which is empty for the
// candy's own.
func paths(at, key string, content map[string]any, v variablesOf) []string {
	var broken []string
	check := func(field, text string, isPath bool) {
		for _, found := range variable.FindAllStringSubmatch(text, -1) {
			if _, known := v.of(found[1], key); !known {
				broken = append(broken, fmt.Sprintf("%s%s: %s names the variable %s, which is no `var` of the candy and none charly supplies (D-CANDYBOX-3)", at, field, text, found[1]))
				return
			}
		}
		if !isPath || strings.HasPrefix(text, "/") {
			return
		}
		// A path that does not start with `/` starts with a variable, whose value does (D-CANDYBOX-3).
		first := variable.FindStringSubmatch(text)
		if first == nil || !strings.HasPrefix(text, first[0]) {
			broken = append(broken, fmt.Sprintf("%s%s: %s is not absolute (D-CANDYBOX-3)", at, field, text))
			return
		}
		values, _ := v.of(first[1], key)
		for _, has := range values {
			if !strings.HasPrefix(has.text, "/") {
				where := ""
				if has.key != "" {
					where = " under os_override." + has.key
				}
				broken = append(broken, fmt.Sprintf("%s%s: %s is not absolute: %s is %q%s (D-CANDYBOX-3)", at, field, text, first[1], has.text, where))
			}
		}
	}
	each := func(field string, visit func(at string, entry map[string]any)) {
		entries := mapping(content[field])
		for _, key := range slices.Sorted(maps.Keys(entries)) {
			visit(field+"."+key, mapping(entries[key]))
		}
	}
	path := func(at string, entry map[string]any, fields ...string) {
		for _, field := range fields {
			if text, ok := entry[field].(string); ok {
				check(at+"."+field, text, true)
			}
		}
	}
	each("file", func(at string, entry map[string]any) {
		check("file", strings.TrimPrefix(at, "file."), true)
		path(at, entry, "link")
		for _, field := range []string{"download", "extract"} {
			if url, ok := mapping(entry[field])["url"].(string); ok {
				check(at+"."+field, url, false)
			}
		}
	})
	each("service", func(at string, entry map[string]any) {
		path(at, entry, "working_dir", "skill_dir", "agent_dir")
		values := texts(entry["env"])
		for _, name := range slices.Sorted(maps.Keys(values)) {
			check(at+".env."+name, values[name], false)
		}
	})
	provided := mapping(mapping(content["provide"])["env"])
	for _, name := range slices.Sorted(maps.Keys(provided)) {
		text, _ := mapping(provided[name])["value"].(string)
		check("provide.env."+name+".value", text, false)
	}
	each("user", func(at string, entry map[string]any) { path(at, entry, "shell") })
	each("export", func(at string, entry map[string]any) { path(at, entry, "path") })
	appended, _ := content["path_append"].([]any)
	for _, entry := range appended {
		if text, ok := entry.(string); ok {
			check("path_append", text, true)
		}
	}
	return broken
}

func mapping(value any) map[string]any { out, _ := value.(map[string]any); return out }

func texts(value any) map[string]string {
	out := map[string]string{}
	for name, text := range mapping(value) {
		out[name], _ = text.(string)
	}
	return out
}
