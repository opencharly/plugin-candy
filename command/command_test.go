package command_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// core is core's side of a call: it answers `get` with the places of the project's nodes.
type core struct {
	pb.UnimplementedCharlyServer
	documents []spec.DocumentReport
}

func (h *core) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	var key spec.StoreKeyWire
	if err := json.Unmarshal(in.GetGet(), &key); err != nil {
		return nil, err
	}
	if key.Document == nil {
		return h.UnimplementedCharlyServer.Get(context.Background(), in)
	}
	answer, err := json.Marshal(spec.StoreValueWire{Document: &h.documents})
	return &pb.GetOutput{Get: answer}, err
}

// call runs `charly candy` with the arguments in the plugin's own process, whose working directory is not
// the project, and returns its output, its errors and its exit status.
func call(t *testing.T, plugin pb.CharlyClient, directory, root string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	stream, err := plugin.Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	request := map[string]any{"config": map[string]any{"args": args}, "directory": directory}
	if root != "" {
		request["repo_root"] = root
	}
	input, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	header := `{"call_id":"` + id + `","key":"subcommand:candy","project":"sha256:` + strings.Repeat("b", 64) + `","deadline":"1m"}`
	if err := stream.Send(&pb.TerminalFrame{HeaderJson: []byte(header), CallId: id, InputJson: input}); err != nil {
		t.Fatal(err)
	}
	output := map[string]string{}
	for {
		frame, err := stream.Recv()
		if err != nil {
			t.Fatalf("receive: %v", err)
		}
		var message struct {
			Chunk struct{ Stream, Data string }
			Exit  *struct {
				Status int `json:"exit_status"`
			}
		}
		if err := json.Unmarshal(frame.GetStreamJson(), &message); err != nil {
			t.Fatal(err)
		}
		if message.Exit != nil {
			return output["stdout"], output["stderr"], message.Exit.Status
		}
		data, err := base64.StdEncoding.DecodeString(message.Chunk.Data)
		if err != nil {
			t.Fatal(err)
		}
		output[message.Chunk.Stream] += string(data)
	}
}

const web = `repo: example/site

# the shop
shop:
    pod:
        description: The shop.
        from: fedora

        inner:          # beside the web server
            description: Written in a deployment.
web:
    description: "A web server."   # short

    package: [nginx]
    os_override:
        arch:
            package:
                # from the repositories
                - nginx-mainline

                - {name: "aur:nginx-extra", config: {}}
    file:
        /srv/www/index.html: {text: hello}
`

// project writes the documents and answers with the places Parse names in them.
func project(t *testing.T) (string, *core) {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "charly.yml"), web)
	write(t, filepath.Join(root, "tool", "charly.yml"), "tool:\n  description: Größe.\n")
	return root, &core{documents: []spec.DocumentReport{
		{File: "tool/charly.yml", Node: []spec.NodePlace{{Name: "tool", Line: 1, Column: 1}}, Reference: &[]spec.ReferencePlace{}},
		{File: "broken.yml", Node: []spec.NodePlace{}, Error: &spec.Error{Code: "invalid", Message: "it is not YAML"}},
		{File: "charly.yml", Reference: &[]spec.ReferencePlace{}, Node: []spec.NodePlace{
			{Name: "shop", Kind: "pod", Line: 4, Column: 1},
			{Name: "shop.inner", Line: 9, Column: 9},
			{Name: "web", Line: 11, Column: 1},
		}},
	}}
}

func write(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestACandyChangesWhereItIsWritten compares the whole document: a change is in the candy that was named,
// and every other line, blank line and comment is as it was.
func TestACandyChangesWhereItIsWritten(t *testing.T) {
	root, host := project(t)
	plugin := plugintest.Start(t, "./testdata/serve", host)
	for name, c := range map[string]struct {
		args     []string
		old, new string // the one place of the document that changes; none does when both are empty
		says     string
	}{
		"a field": {[]string{"set", "web", "description", "Files."},
			`"A web server."   # short`, `Files. # short`, "charly.yml: set description of web\n"},
		"a field in a new mapping": {[]string{"set", "web", "mount.site", "{path: /srv/www}"},
			"{text: hello}\n", "{text: hello}\n    mount:\n        site: {path: /srv/www}\n", "charly.yml: set mount.site of web\n"},
		"a field of a candy in a deployment": {[]string{"set", "shop.inner", "description", "Inner."},
			"Written in a deployment.", "Inner.", "charly.yml: set description of shop.inner\n"},
		"the value it has": {[]string{"set", "web", "package", "[nginx]"},
			"", "", "charly.yml: package of web is that already\n"},
		"a package for a new family": {[]string{"add-deb", "web", "nginx-light", "nginx-light"},
			"config: {}}\n", "config: {}}\n        debian:\n            package:\n                - nginx-light\n", "charly.yml: added nginx-light to web for debian\n"},
		"a package beside others": {[]string{"add-pac", "web", "nginx-mainline", "certbot"},
			"config: {}}\n", "config: {}}\n                - certbot\n", "charly.yml: added certbot to web for arch\n"},
		"a package from the AUR": {[]string{"add-aur", "web", "aur:one", "two"},
			"config: {}}\n", "config: {}}\n                - aur:one\n                - aur:two\n", "charly.yml: added aur:one, aur:two to web for arch\n"},
		"a package that is there": {[]string{"add-aur", "web", "nginx-extra"},
			"", "", "charly.yml: web has each of these packages for arch\n"},
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(root, "charly.yml")
			write(t, file, web)
			if strings.Count(web, c.old) != 1 && c.old != "" {
				t.Fatalf("%q is not once in the document", c.old)
			}
			stdout, stderr, status := call(t, plugin, filepath.Join(root, "tool"), root, c.args...)
			if status != 0 || stderr != "" || stdout != c.says {
				t.Errorf("status %d, stdout %q, stderr %q; want %q", status, stdout, stderr, c.says)
			}
			if got, want := read(t, file), strings.Replace(web, c.old, c.new, 1); got != want {
				t.Errorf("the document is now\n%s\nwant\n%s", got, want)
			}
			if got := read(t, filepath.Join(root, "tool", "charly.yml")); got != "tool:\n  description: Größe.\n" {
				t.Errorf("the other document is now\n%s", got)
			}
		})
	}
}

// TestNodesOfOneLineAreToldApart: core counts columns in characters, not in bytes.
func TestNodesOfOneLineAreToldApart(t *testing.T) {
	root, host := project(t)
	file := filepath.Join(root, "tool", "charly.yml")
	line := "tool: {description: Größe., one: {description: x}, two: {description: y}}\n"
	write(t, file, line)
	before, _, _ := strings.Cut(line, "two:")
	host.documents[0].Node = []spec.NodePlace{{Name: "tool.two", Line: 1, Column: spec.Line(len([]rune(before)) + 1)}}
	if _, stderr, status := call(t, plugintest.Start(t, "./testdata/serve", host), root, root, "set", "tool.two", "description", "z"); status != 0 {
		t.Fatal(stderr)
	}
	if got, want := read(t, file), strings.Replace(line, "description: y", "description: z", 1); got != want {
		t.Errorf("the document is now\n%s\nwant\n%s", got, want)
	}
}

// TestARefusedCallChangesNothing: the error names what is wrong, and the document stays.
func TestARefusedCallChangesNothing(t *testing.T) {
	root, host := project(t)
	outside := filepath.Join(t.TempDir(), "charly.yml")
	write(t, outside, "far:\n  description: Another project's.\n")
	if err := os.Symlink(outside, filepath.Join(root, "link.yml")); err != nil {
		t.Fatal(err)
	}
	host.documents = append(host.documents,
		spec.DocumentReport{File: "link.yml", Node: []spec.NodePlace{{Name: "far", Line: 1, Column: 1}}, Reference: &[]spec.ReferencePlace{}},
		spec.DocumentReport{File: "tool/charly.yml", Node: []spec.NodePlace{{Name: "moved", Line: 7, Column: 1}}, Reference: &[]spec.ReferencePlace{}})
	plugin := plugintest.Start(t, "./testdata/serve", host)
	for name, c := range map[string]struct {
		args []string
		root string
		says string
	}{
		"no arguments":            {nil, root, "usage: charly candy set"},
		"an unknown subcommand":   {[]string{"add-apk", "web", "x"}, root, `no subcommand "add-apk"`},
		"set without a value":     {[]string{"set", "web", "description"}, root, "usage:"},
		"add without a package":   {[]string{"add-rpm", "web"}, root, "usage:"},
		"an option for a package": {[]string{"add-rpm", "web", "--yes"}, root, `"--yes" is not a package`},
		"an empty path":           {[]string{"set", "web", "mount..path", "/x"}, root, "is not the path of a field"},
		"a value that is no YAML": {[]string{"set", "web", "description", "{"}, root, "as YAML"},
		"a path through a text":   {[]string{"set", "web", "description.x", "y"}, root, "expected mapping"},
		"outside a project":       {[]string{"set", "web", "description", "x"}, "", root + " is not in a project"},
		"a deployment":            {[]string{"set", "shop", "description", "x"}, root, "shop is a pod, not a candy"},
		"no such candy":           {[]string{"set", "none", "description", "x"}, root, "has no candy none\nbroken.yml: it is not YAML"},
		"a file outside":          {[]string{"set", "far", "description", "x"}, root, "path escapes from parent"},
		"a file that changed":     {[]string{"set", "moved", "description", "x"}, root, "changed since core read it"},
	} {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, status := call(t, plugin, root, c.root, c.args...)
			if status != 1 || stdout != "" || !strings.Contains(stderr, c.says) {
				t.Errorf("status %d, stdout %q, stderr %q; want an error with %q", status, stdout, stderr, c.says)
			}
			if read(t, filepath.Join(root, "charly.yml")) != web || !strings.Contains(read(t, outside), "Another project's.") {
				t.Error("a document changed")
			}
		})
	}
	t.Run("a list that is a text", func(t *testing.T) {
		write(t, filepath.Join(root, "tool", "charly.yml"), "tool:\n  os_override:\n    fedora: {package: x}\n")
		if _, stderr, status := call(t, plugin, root, root, "add-rpm", "tool", "y"); status != 1 || !strings.Contains(stderr, "tool/charly.yml:3: os_override.fedora.package is not a list") {
			t.Errorf("status %d, stderr %q", status, stderr)
		}
	})
}

// TestHelpNamesEverySubcommand: the manifest's check reads `params` in it.
func TestHelpNamesEverySubcommand(t *testing.T) {
	plugin := plugintest.Start(t, "./testdata/serve", nil)
	for _, args := range [][]string{{"--help"}, {"params", "-h"}} {
		stdout, stderr, status := call(t, plugin, "/", "", args...)
		if status != 0 || stderr != "" {
			t.Fatalf("status %d, stderr %q", status, stderr)
		}
		for _, word := range []string{"set", "add-rpm", "add-deb", "add-pac", "add-aur", "params"} {
			if !strings.Contains(stdout, "charly candy "+word+" ") {
				t.Errorf("%v: the help has no %s:\n%s", args, word, stdout)
			}
		}
	}
}

// TestParamsGeneratesTheTypes: from the schema beside the candy's document, and from one the flags name.
func TestParamsGeneratesTheTypes(t *testing.T) {
	root, host := project(t)
	plugin := plugintest.Start(t, "./testdata/serve", host)
	tool := filepath.Join(root, "tool")
	schema, out := filepath.Join(tool, "schema", "tool.cue"), filepath.Join(tool, "params", "cue_types_gen.go")
	write(t, schema, "package schema\n\n#Tool: {name!: string}\n")
	for _, form := range [][]string{{"params", "tool"}, {"params", "--schema", "tool/schema", "--pkg", "params", "--out", "tool/params/cue_types_gen.go"}} {
		step := func(says string, want int, more ...string) {
			t.Helper()
			stdout, stderr, status := call(t, plugin, root, root, append(form, more...)...)
			if status != want || stdout+stderr != says {
				t.Fatalf("%v: status %d, output %q; want %d and %q", more, status, stdout+stderr, want, says)
			}
		}
		if err := os.RemoveAll(filepath.Dir(out)); err != nil {
			t.Fatal(err)
		}
		stale := "tool/params/cue_types_gen.go is not what tool/schema generates; run the command without --check\n"
		step(stale, 1, "--check")
		if _, err := os.Stat(out); err == nil {
			t.Fatal("--check wrote the file")
		}
		step("wrote tool/params/cue_types_gen.go\n", 0)
		if got := read(t, out); !strings.Contains(got, "package params") || !strings.Contains(got, "`yaml:\"name,omitempty\" json:\"name\"`") {
			t.Fatalf("generated\n%s", got)
		}
		step("tool/params/cue_types_gen.go is current\n", 0, "--check")
		step("tool/params/cue_types_gen.go is current\n", 0)
		write(t, out, "package params\n")
		step(stale, 1, "--check")
		if read(t, out) != "package params\n" {
			t.Fatal("--check changed the file")
		}
	}
	for _, args := range [][]string{{}, {"--check"}, {"--schema", "tool/schema"}, {"tool", "other"}, {"tool", "--out", "x"}, {"--pkg"}, {"--all"}} {
		if _, stderr, status := call(t, plugin, root, root, append([]string{"params"}, args...)...); status != 1 || !strings.Contains(stderr, "usage:") {
			t.Errorf("params %v: status %d, stderr %q; want the usage", args, status, stderr)
		}
	}
}
