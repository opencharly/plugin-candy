package validate

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

func check(t *testing.T, body string) []string {
	t.Helper()
	in := spec.ValidateInput{Identity: "tool"}
	if err := json.Unmarshal([]byte(body), &in.Body); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	got, err := Candy(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestACandyIsHeldToItsRules: each want is a part of the one diagnostic; an empty one is a valid candy.
func TestACandyIsHeldToItsRules(t *testing.T) {
	for body, want := range map[string]string{
		`{"description":"d","package":["jq"]}`: "",
		`{"description":"d","from":"base"}`:    "",
		`{"description":"d","require":["a"]}`:  "",
		`{"description":"d"}`:                  "has no substance",
		`{"description":"d","step":[{"check":"c","command":"true"}],"on":[{"node":"n"}]}`:                         "has no substance",
		`{"description":"d","inner":{"description":"d","package":["jq"]}}`:                                        "",
		`{"description":"d","inner":{"description":"d"}}`:                                                         "inner: has no substance",
		`{"description":"d","user":{"description":{"uid":1}}}`:                                                    "",
		`{"description":"d","var":{"ROOT":"/srv"},"file":{"${ROOT}/a":{"content":"a"}}}`:                          "",
		`{"description":"d","file":{"${HOME}/${USER}-${ARCH}":{"content":"a"}}}`:                                  "",
		`{"description":"d","file":{"${NO}/a":{"content":"a"}}}`:                                                  "file: ${NO}/a names the variable NO",
		`{"description":"d","file":{"${USER}/a":{"content":"a"}}}`:                                                "is not absolute: USER is \"user\" (D",
		`{"description":"d","var":{"ROOT":"srv"},"file":{"${ROOT}/a":{"content":"a"}}}`:                           "is not absolute: ROOT is \"srv\" (D",
		`{"description":"d","file":{"/a":{"link":"${NO}/b"}}}`:                                                    "file./a.link: ${NO}/b",
		`{"description":"d","file":{"/a":{"download":{"url":"https://e.org/${NO}"}}}}`:                            "file./a.download: https://e.org/${NO}",
		`{"description":"d","file":{"/a":{"extract":{"url":"https://e.org/${NO}"}}}}`:                             "file./a.extract: https://e.org/${NO}",
		`{"description":"d","file":{"/a":{"download":{"url":"https://e.org/${ARCH}"}}}}`:                          "",
		`{"description":"d","file":{"/a":{"content":"echo ${NO}"}}}`:                                              "",
		`{"description":"d","service":{"web":{"working_dir":"${NO}/b"}}}`:                                         "service.web.working_dir",
		`{"description":"d","service":{"web":{"skill_dir":"${NO}/b"}}}`:                                           "service.web.skill_dir",
		`{"description":"d","service":{"web":{"agent_dir":"${NO}/b"}}}`:                                           "service.web.agent_dir",
		`{"description":"d","user":{"web":{"shell":"${NO}/b"}}}`:                                                  "user.web.shell",
		`{"description":"d","export":{"web":{"path":"${NO}/b"}}}`:                                                 "export.web.path",
		`{"description":"d","path_append":["${NO}/b"]}`:                                                           "path_append: ${NO}/b",
		`{"description":"d","inner":{"description":"d","path_append":["${NO}/b"]}}`:                               "inner: path_append",
		`{"description":"d","path_append":["${R}/b"],"os_override":{"arch":{"var":{"R":"/r"}}}}`:                  "",
		`{"description":"d","var":{"R":"/r"},"os_override":{"arch":{"path_append":["${R}/b"]}}}`:                  "",
		`{"description":"d","package":["jq"],"os_override":{"arch":{"path_append":["${NO}/b"]}}}`:                 "os_override.arch: path_append",
		`{"description":"d","var":{"R":"/r"},"os_override":{"a":{"var":{"R":"r"},"path_append":["${R}/b"]}}}`:     "os_override.a: path_append: ${R}/b is not absolute: R is \"r\" under os_override.a",
		`{"description":"d","service":{"web":{"env":{"A":"${NO}/b"}}}}`:                                           "service.web.env.A: ${NO}/b names the variable NO",
		`{"description":"d","service":{"web":{"env":{"A":"${UID}"}}}}`:                                            "",
		`{"description":"d","provide":{"env":{"A":{"value":"${NO}/tool"}}}}`:                                      "provide.env.A.value: ${NO}/tool names the variable NO",
		`{"description":"d","var":{"R":"r"},"provide":{"env":{"A":{"value":"${R}/${HOME}"}}}}`:                    "",
		`{"description":"d","package":["jq"],"os_override":{"arch":{"provide":{"env":{"A":{"value":"${NO}"}}}}}}`: "os_override.arch: provide.env.A.value: ${NO}",
		// Two systems with a value each: every value is judged, the wrong one is named.
		`{"description":"d","path_append":["${R}/b"],"os_override":{"arch":{"var":{"R":"/opt"}},"debian":{"var":{"R":"/usr"}}}}`: "",
		`{"description":"d","path_append":["${R}/b"],"os_override":{"arch":{"var":{"R":"/opt"}},"debian":{"var":{"R":"r"}}}}`:    "path_append: ${R}/b is not absolute: R is \"r\" under os_override.debian",
		`{"description":"d","path_append":["${R}/b"],"os_override":{"arch":{"var":{"R":"r"}},"debian":{"var":{"R":"/usr"}}}}`:    "path_append: ${R}/b is not absolute: R is \"r\" under os_override.arch",
		`{"description":"d","var":{"R":"/srv"},"path_append":["${R}/b"],"os_override":{"debian":{"var":{"R":"r"}}}}`:             "path_append: ${R}/b is not absolute: R is \"r\" under os_override.debian",
		`{"description":"d","var":{"R":"r"},"path_append":["${R}/b"],"os_override":{"debian":{"var":{"R":"/srv"}}}}`:             "path_append: ${R}/b is not absolute: R is \"r\" (D",
		`{"description":"d","var":{"R":"r"},"package":["jq"],"os_override":{"debian":{"path_append":["${R}/b"]}}}`:               "os_override.debian: path_append: ${R}/b is not absolute: R is \"r\" (D",
		// A system can match both keys, and only the system says so.
		`{"description":"d","var":{"R":"r"},"package":["jq"],"os_override":{"arch":{"var":{"R":"/srv"}},"cachyos":{"path_append":["${R}/b"]}}}`: "",
		`{"description":"d","var":{"A":"a"},"path_append":["/x/${A}"]}`:                                                                         "",
	} {
		got := check(t, body)
		for range 64 { // the same candy has the same answer every time
			if again := check(t, body); !slices.Equal(again, got) {
				t.Fatalf("%s:\n got %q\nthen %q", body, got, again)
			}
		}
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || !strings.Contains(got[0], want) || strings.HasPrefix(want, "file") && !strings.HasPrefix(got[0], want)) {
			t.Errorf("%s:\n got %q\nwant %q", body, got, want)
		}
	}
}

// TestTwoWrongValuesAreBothNamedInOneOrder: core shows the same text for the same candy.
func TestTwoWrongValuesAreBothNamedInOneOrder(t *testing.T) {
	for _, body := range []string{
		`{"description":"d","path_append":["${R}/b"],"os_override":{"debian":{"var":{"R":"d"}},"arch":{"var":{"R":"a"}}}}`,
		`{"description":"d","package":["jq"],"os_override":{"debian":{"path_append":["d"]},"arch":{"path_append":["a"]}}}`,
	} {
		for range 64 {
			got := check(t, body)
			if len(got) != 2 || !strings.Contains(got[0], "os_override.arch") || !strings.Contains(got[1], "os_override.debian") {
				t.Fatalf("%q", got)
			}
		}
	}
}
