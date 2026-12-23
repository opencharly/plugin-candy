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

// supplied names the variables charly supplies, each with a value of the form it has (D-SCH-7).
var supplied = map[string]string{"HOME": "/home/user", "USER": "user", "UID": "1000", "GID": "1000", "ARCH": "amd64", "BUILD_ARCH": "x86_64"}

var variable = regexp.MustCompile(`\$\{([A-Z_][A-Z0-9_]*)\}`)

// Candy checks a candy or a box, and every candy inside it: it has substance (D-VAL-8), and its paths and
// download URLs name variables it has (D-VAL-26).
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
		broken = append(broken, at+"has no substance: it needs content, `from`, `require` or an inner candy (D-VAL-8)")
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

// variables checks the candy's own content, and its content on each `os` of its `os_override`, whose
// variables go before the candy's.
func variables(at string, body map[string]any) []string {
	own := values(body)
	override := mapping(body["os_override"])
	known := maps.Clone(own)
	for _, os := range override {
		for word, value := range values(mapping(os)) {
			if _, ok := own[word]; !ok {
				known[word] = value
			}
		}
	}
	broken := paths(at, body, known)
	for _, os := range slices.Sorted(maps.Keys(override)) {
		there := maps.Clone(own)
		maps.Copy(there, values(mapping(override[os])))
		broken = append(broken, paths(at+"os_override."+os+": ", mapping(override[os]), there)...)
	}
	return broken
}

func values(content map[string]any) map[string]string {
	out := maps.Clone(supplied)
	for word, value := range mapping(content["var"]) {
		out[word], _ = value.(string)
	}
	return out
}

// paths checks the paths and the download URLs of one content against the values its variables have.
func paths(where string, content map[string]any, value map[string]string) []string {
	var broken []string
	check := func(field, text string, isPath bool) {
		for _, found := range variable.FindAllStringSubmatch(text, -1) {
			if _, ok := value[found[1]]; !ok {
				broken = append(broken, fmt.Sprintf("%s%s: %s names the variable %s, which is no `var` of the candy and none charly supplies (D-VAL-26)", where, field, text, found[1]))
				return
			}
		}
		result := variable.ReplaceAllStringFunc(text, func(found string) string { return value[found[2:len(found)-1]] })
		if isPath && !strings.HasPrefix(result, "/") {
			broken = append(broken, fmt.Sprintf("%s%s: %s is not absolute: it gives %s (D-VAL-26)", where, field, text, result))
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
	each("service", func(at string, entry map[string]any) { path(at, entry, "working_dir", "skill_dir", "agent_dir") })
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
