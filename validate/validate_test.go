package validate

import (
	"encoding/json"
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
		`{"description":"d","step":[{"check":"c","command":"true"}],"on":[{"node":"n"}]}`:                     "has no substance",
		`{"description":"d","inner":{"description":"d","package":["jq"]}}`:                                    "",
		`{"description":"d","inner":{"description":"d"}}`:                                                     "inner: has no substance",
		`{"description":"d","user":{"description":{"uid":1}}}`:                                                "",
		`{"description":"d","var":{"ROOT":"/srv"},"file":{"${ROOT}/a":{"content":"a"}}}`:                      "",
		`{"description":"d","file":{"${HOME}/${USER}-${ARCH}":{"content":"a"}}}`:                              "",
		`{"description":"d","file":{"${NO}/a":{"content":"a"}}}`:                                              "file: ${NO}/a names the variable NO",
		`{"description":"d","file":{"${USER}/a":{"content":"a"}}}`:                                            "is not absolute: it gives user/a",
		`{"description":"d","var":{"ROOT":"srv"},"file":{"${ROOT}/a":{"content":"a"}}}`:                       "is not absolute: it gives srv/a",
		`{"description":"d","file":{"/a":{"link":"${NO}/b"}}}`:                                                "file./a.link: ${NO}/b",
		`{"description":"d","file":{"/a":{"download":{"url":"https://e.org/${NO}"}}}}`:                        "file./a.download: https://e.org/${NO}",
		`{"description":"d","file":{"/a":{"extract":{"url":"https://e.org/${NO}"}}}}`:                         "file./a.extract: https://e.org/${NO}",
		`{"description":"d","file":{"/a":{"download":{"url":"https://e.org/${ARCH}"}}}}`:                      "",
		`{"description":"d","file":{"/a":{"content":"echo ${NO}"}}}`:                                          "",
		`{"description":"d","service":{"web":{"working_dir":"${NO}/b"}}}`:                                     "service.web.working_dir",
		`{"description":"d","service":{"web":{"skill_dir":"${NO}/b"}}}`:                                       "service.web.skill_dir",
		`{"description":"d","service":{"web":{"agent_dir":"${NO}/b"}}}`:                                       "service.web.agent_dir",
		`{"description":"d","user":{"web":{"shell":"${NO}/b"}}}`:                                              "user.web.shell",
		`{"description":"d","export":{"web":{"path":"${NO}/b"}}}`:                                             "export.web.path",
		`{"description":"d","path_append":["${NO}/b"]}`:                                                       "path_append: ${NO}/b",
		`{"description":"d","inner":{"description":"d","path_append":["${NO}/b"]}}`:                           "inner: path_append",
		`{"description":"d","path_append":["${R}/b"],"os_override":{"arch":{"var":{"R":"/r"}}}}`:              "",
		`{"description":"d","var":{"R":"/r"},"os_override":{"arch":{"path_append":["${R}/b"]}}}`:              "",
		`{"description":"d","package":["jq"],"os_override":{"arch":{"path_append":["${NO}/b"]}}}`:             "os_override.arch: path_append",
		`{"description":"d","var":{"R":"/r"},"os_override":{"a":{"var":{"R":"r"},"path_append":["${R}/b"]}}}`: "it gives r/b",
	} {
		got := check(t, body)
		if want == "" && len(got) != 0 || want != "" && (len(got) != 1 || !strings.Contains(got[0], want) || strings.HasPrefix(want, "file") && !strings.HasPrefix(got[0], want)) {
			t.Errorf("%s:\n got %q\nwant %q", body, got, want)
		}
	}
}
