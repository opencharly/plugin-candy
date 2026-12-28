package build

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/climodel"
	"github.com/opencharly/spec/spec"
)

// load is the nodes of a load. It has no store.
type load map[string]string

func (l load) Project(_ context.Context, name string) (spec.Resolved, error) {
	var value spec.Opaque
	body, ok := l[name]
	if !ok {
		return spec.Resolved{}, callerror.Errorf("invalid", "no node is named %q", name)
	}
	return spec.Resolved{Value: value}, json.Unmarshal([]byte(body), &value)
}

func (load) Get(context.Context, spec.StoreKeyWire) (spec.StoreValueWire, error) {
	return spec.StoreValueWire{}, callerror.Errorf("not_found", "nothing is stored")
}

func (load) Put(context.Context, spec.PutInputWire) (spec.PutOutput, error) {
	return spec.PutOutput{}, callerror.Errorf("not_found", "nothing is stored")
}

// actions reads an IR as the row receives it: the contract refuses what is not one, and fills in its defaults.
func actions(t *testing.T, text string) []spec.Action {
	t.Helper()
	var in spec.BuildInput
	request := fmt.Sprintf(`{"identity":"box","start":{"form":"image","digest":"sha256:%064d"},"form":"image","ir":%s}`, 1, text)
	if err := climodel.DecodeReceivedJSON("#BuildInput", []byte(request), &in); err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return in.Ir
}

// copied is the digest of the one file that the examples copy.
const copied = "sha256:3333333333333333333333333333333333333333333333333333333333333333"

// everyAction is the IR of the examples. TestAnImageHasTheEffectOfEachAction builds it too.
func everyAction(t *testing.T) string {
	t.Helper()
	ir, err := os.ReadFile("testdata/every-action.json")
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(ir), "DIGEST", copied)
}

func written(t *testing.T, sys system, ir string) (string, error) {
	t.Helper()
	w := &writer{system: sys, dir: t.TempDir(),
		content: func(_ context.Context, digest spec.Digest) ([]byte, error) {
			return []byte("the content of " + digest), nil
		}}
	err := w.write(t.Context(), actions(t, ir))
	text := w.text.String()
	files, globErr := filepath.Glob(filepath.Join(w.dir, "file-*"))
	if globErr != nil {
		t.Fatal(globErr)
	}
	slices.SortFunc(files, func(a, b string) int { return len(a)*1000 + strings.Compare(a, b) - len(b)*1000 })
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		text += fmt.Sprintf("--- %s %#o\n%s\n", filepath.Base(file), info.Mode(), data)
	}
	return text, err
}

var debian = system{manager: "apt", user: "ada", init: "supervisord", format: "supervisord", unitDir: "/etc/supervisor/conf.d", initStart: []string{"/usr/bin/supervisord", "-n"}}

// TestTheContainerfileOfEachAction holds the text of the IR that TestAnImageHasTheEffectOfEachAction builds (D-IR-3).
// The content of the copied file differs: only that test has a store.
func TestTheContainerfileOfEachAction(t *testing.T) {
	got, err := written(t, debian, everyAction(t))
	if err != nil {
		t.Fatal(err)
	}
	systemd := system{manager: "apt", user: "ada", init: "systemd", format: "systemd", unitDir: "/etc/systemd/system"}
	for _, sys := range []system{systemd, debian} {
		for _, ir := range []string{
			`[{"service":{"name":"web","exec":"web --port 80","after":["store"],"user":"daemon","restart":"on_failure","stop_timeout":"1500ms"}}]`,
			`[{"service":{"name":"store","exec":"store"}}]`,
			`[{"service":{"name":"web"}}]`,
		} {
			text, err := written(t, sys, ir)
			if err != nil {
				t.Fatal(err)
			}
			got += "=== " + sys.init + " " + ir + "\n" + text
		}
	}
	for _, manager := range []spec.PackageManager{"dnf", "pacman", "zypper"} {
		text, err := written(t, system{manager: manager}, `[{"package_repo":{"name":"tools","url":"https://example.org/tools"}},{"package":{"name":"jq"}},{"package":{"name":"git"}}]`)
		if err != nil {
			t.Fatal(err)
		}
		got += "=== " + string(manager) + "\n" + text
	}
	Golden(t, "testdata/every-action.txt", got)
}

func TestEveryWordOfTheIRIsWritten(t *testing.T) {
	seen := map[string]bool{"package_repo": true} // it is in a text of its own
	for _, action := range actions(t, everyAction(t)) {
		seen[wordOf(action)] = true
	}
	alternatives, err := json.Marshal(spec.ActionAlt{})
	if err != nil {
		t.Fatal(err)
	}
	var words map[string]any
	if err := json.Unmarshal(alternatives, &words); err != nil {
		t.Fatal(err)
	}
	if len(words) == 0 {
		t.Fatal("the contract names no action")
	}
	for word := range words {
		if !seen[word] {
			t.Errorf("no example has the action %s", word)
		}
	}
}

// TestAnImageStartsWhatItsBoxSays: the entrypoint of the box goes before that of the init, which an image has for its
// services only (D-CANDY-3).
func TestAnImageStartsWhatItsBoxSays(t *testing.T) {
	const service, none = `[{"service":{"name":"web","exec":"web"}}]`, `[{"env":{"name":"A","value":"a","append":false}}]`
	own, noStart := debian, debian
	own.entrypoint, noStart.initStart = []string{"/run-me", "$HOME"}, nil
	for _, c := range []struct {
		sys      system
		ir, want string
	}{
		{own, service, `ENTRYPOINT ["/run-me","$HOME"]`}, {own, none, `ENTRYPOINT ["/run-me","$HOME"]`},
		{debian, service, `ENTRYPOINT ["/usr/bin/supervisord","-n"]`}, {debian, none, ""}, {noStart, service, ""},
	} {
		text, err := written(t, c.sys, c.ir)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "ENTRYPOINT") {
				got = append(got, strings.TrimSpace(line))
			}
		}
		if strings.Join(got, "\n") != c.want {
			t.Errorf("%s with %q: got %q, want %q", c.ir, c.sys.entrypoint, got, c.want)
		}
	}
}

// TestAFileTakesTheScopeOfItsAction unless it has one of its own, and an owner goes before both (D-IR-8).
func TestAFileTakesTheScopeOfItsAction(t *testing.T) {
	for ir, want := range map[string]string{
		`[{"file":{"path":"/a","content":""},"scope":"user"}]`:                                   "--chown=ada ",
		`[{"file":{"path":"/a","content":"","scope":"system"},"scope":"user"}]`:                  "--chown=0:0 ",
		`[{"file":{"path":"/a","content":"","scope":"user","owner":"daemon"},"scope":"system"}]`: "--chown=daemon ",
	} {
		if got, err := written(t, debian, ir); err != nil || !strings.Contains(got, "COPY "+want) {
			t.Errorf("%s: got %s, %v, want %s", ir, got, err, want)
		}
	}
}

func TestWhatCannotBeWrittenIsRefused(t *testing.T) {
	for _, c := range []struct {
		sys      system
		ir, want string
	}{
		{debian, `[{"package":{"name":"npm:typescript"}}]`, "a package of the build-time manager npm cannot be built yet"},
		{system{manager: "apk"}, `[{"package":{"name":"jq"}}]`, `the package manager "apk" is not known`},
		{system{}, `[{"file":{"path":"/a","content":"","scope":"user"}}]`, "names no `base_user`"},
		{system{}, `[{"command":{"command":"true","guard":{"creates":"/a"}},"scope":"user"}]`, "names no `base_user`"},
		{debian, `[{"env":{"name":"A","value":"a\nb","append":false}}]`, "A: the value of a variable of an image is one line"},
		{system{init: "openrc", format: "openrc", unitDir: "/a"}, `[{"service":{"name":"web","exec":"a"}}]`, `the init openrc has the format "openrc"`},
		{system{init: "supervisord", format: "supervisord", unitDir: "/a"}, `[{"service":{"name":"web","exec":"a","scope":"user"}}]`, "names no `base_user`"},
		{system{init: "supervisord", format: "supervisord"}, `[{"service":{"name":"web","exec":"a"}}]`, "names no `unit_dir`"},
	} {
		if _, err := written(t, c.sys, c.ir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.ir, err, c.want)
		}
	}
}

// TestAWordTheWriterDoesNotKnowIsAnError: the contract refuses these today, and one that has a new word must not make
// an image without it.
func TestAWordTheWriterDoesNotKnowIsAnError(t *testing.T) {
	for want, ir := range map[string][]spec.Action{
		"action 1, file: invalid: /a has no effect":                      {{"file": map[string]any{"path": "/a", "socket": true}}},
		`action 1, file: strconv.ParseUint: parsing "9": invalid syntax`: {{"file": map[string]any{"path": "/a", "content": "", "mode": "9"}}},
		"action 2, reboot: invalid: no such action":                      {{"env": map[string]any{"name": "A", "value": "a"}}, {"reboot": map[string]any{}}},
	} {
		w := &writer{system: debian, dir: t.TempDir()}
		if err := w.write(t.Context(), ir); err == nil || err.Error() != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func TestAnArchiveWithoutAModeKeepsItsOwn(t *testing.T) {
	got, err := written(t, debian, `[{"file":{"path":"/srv/tree","extract":{"url":"https://example.org/a.tar.gz"}}}]`)
	if want := "FROM start\nADD --chown=0:0 --unpack=true [\"https://example.org/a.tar.gz\",\"/srv/tree/\"]\nUSER ada\n"; err != nil || got != want {
		t.Errorf("got %s, %v, want %s", got, err, want)
	}
}

// TestAnActionOfAnotherShapeIsAnError: none of its fields is lost without a word.
func TestAnActionOfAnotherShapeIsAnError(t *testing.T) {
	for _, word := range []string{"package", "package_repo", "file", "service", "user", "env", "command"} {
		w := &writer{system: debian, dir: t.TempDir()}
		if err := w.write(t.Context(), []spec.Action{{word: "text"}}); err == nil || !strings.HasPrefix(err.Error(), "action 1, "+word+": json: cannot unmarshal") {
			t.Errorf("%s: got %v", word, err)
		}
	}
}

// TestARepositoryIsNotWrittenWithoutItsKey. TestNodeOfARepository installs from one with its key.
func TestARepositoryIsNotWrittenWithoutItsKey(t *testing.T) {
	for address, want := range map[string]string{
		"https://none.example": "action 1, package_repo: unavailable: no key",
		"https://page.example": "action 1, package_repo: package_repo tools: the key of https://page.example: it is no OpenPGP public key, or it is cut off",
	} {
		w := &writer{system: debian, dir: t.TempDir(), key: func(_ context.Context, asked string) ([]byte, error) {
			if asked == "https://none.example" {
				return nil, callerror.Errorf("unavailable", "no key")
			}
			return []byte("<html>"), nil
		}}
		ir := actions(t, `[{"package_repo":{"name":"tools","url":"https://example.org/debian","gpgkey":"`+address+`"}}]`)
		if err := w.write(t.Context(), ir); err == nil || err.Error() != want || w.files != 0 {
			t.Errorf("%s: got %v and %d files", address, err, w.files)
		}
	}
}

func TestTheSystemIsThatOfTheSource(t *testing.T) {
	l := load{
		"mine":            `{"from":"deb.base","entrypoint":["/run-me"]}`,
		"deb.base":        `{"from":"captured","entrypoint":["/not-me"]}`,
		"deb.captured":    `{"create":{"from":"image"}}`,
		"deb.image":       `{"oci":"debian","os":"sys.debian"}`,
		"deb.sys.debian":  `{"package_manager":"apt","base_user":"ada","init":{"container":"mini","system":"systemd"}}`,
		"deb.sys.mini":    `{"format":"supervisord","unit_dir":"/units","entrypoint":["/mini"]}`,
		"circle":          `{"from":"circle-two"}`,
		"circle-two":      `{"from":"circle"}`,
		"no-os":           `{"from":"volume-only"}`,
		"volume-only":     `{"oci":"data"}`,
		"unknown-init":    `{"from":"unknown-init-of"}`,
		"unknown-init-of": `{"oci":"a","os":"half"}`,
		"own-text":        `{"oci":"a","os":"half","entrypoint":"/run"}`,
		"unknown-os":      `{"oci":"a","os":"none"}`,
		"list-os":         `{"oci":"a","os":"list"}`,
		"list":            `{"package_manager":["apt"]}`,
		"half":            `{"package_manager":"apt","init":{"container":"nobody","system":"nobody"}}`,
	}
	got, err := systemOf(t.Context(), l, "mine")
	if want := (system{manager: "apt", user: "ada", init: "deb.sys.mini", format: "supervisord", unitDir: "/units", entrypoint: []string{"/run-me"}, initStart: []string{"/mini"}}); err != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
	for name, want := range map[spec.Ref]string{
		"circle": "circle starts from itself", "no-os": "volume-only names no `os`",
		"own-text": "the entrypoint of own-text: json: cannot", "unknown-os": `no node is named "none"`, "list-os": "list: json: cannot",
		"unknown-init": `no node is named "nobody"`, "nobody": `no node is named "nobody"`,
	} {
		if _, err := systemOf(t.Context(), l, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", name, err, want)
		}
	}
}

func TestOtherFormsWaitForTheirWriter(t *testing.T) {
	for _, in := range []spec.BuildInput{
		{Identity: "mine", Form: "disk", Start: spec.WireArtifactRef{Form: "image"}},
		{Identity: "mine", Form: "image", Start: spec.WireArtifactRef{Form: "disk"}},
	} {
		if _, err := image(t.Context(), load{}, in); err == nil || !strings.Contains(err.Error(), "yet") {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

func TestAServiceStartsAfterThoseItNames(t *testing.T) {
	got := levels(actions(t, `[
		{"service":{"name":"c","exec":"c","after":["b","a"]}},
		{"service":{"name":"b","exec":"b","after":["a"]}},
		{"service":{"name":"a","exec":"a"}},
		{"service":{"name":"x","exec":"x","after":["y"]}},
		{"service":{"name":"y","exec":"y","after":["x"]}}]`))
	if got["a"] != 0 || got["b"] != 1 || got["c"] != 2 || got["x"] > 5 || got["y"] > 5 {
		t.Errorf("got %v", got)
	}
}
