package build

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// machine is a core whose local document has this section.
type machine struct {
	load
	section spec.Opaque
}

func (m machine) Get(context.Context, spec.StoreKeyWire) (spec.StoreValueWire, error) {
	return spec.StoreValueWire{Config: &m.section}, nil
}

func TestTheSectionSaysHowTheMachineBuilds(t *testing.T) {
	for _, c := range []struct {
		section  spec.Opaque
		parallel int
		noCache  bool
	}{
		{spec.Opaque{}, 0, false},
		{spec.Opaque{"action_concurrency": 3.0, "action_concurrency_limit": 1.0}, 3, false},
		{spec.Opaque{"action_concurrency": "auto"}, runtime.NumCPU(), false},
		{spec.Opaque{"action_concurrency": "auto", "action_concurrency_limit": 1.0}, 1, false},
		{spec.Opaque{"cache": "none"}, 0, true},
	} {
		got, err := optionsOf(t.Context(), machine{section: c.section})
		if err != nil || got.daemon.MaxParallelism != c.parallel || got.noCache != c.noCache {
			t.Errorf("%v: got %+v, %v", c.section, got, err)
		}
	}
	if _, err := optionsOf(t.Context(), machine{section: spec.Opaque{"cache": 1.0}}); err == nil {
		t.Error("a cache that is a number is taken")
	}
	for _, place := range []string{"image", "registry", "ci"} {
		if _, err := optionsOf(t.Context(), machine{section: spec.Opaque{"cache": place}}); err == nil || !strings.Contains(err.Error(), `cannot be kept in "`+place+`" yet`) {
			t.Errorf("%s: got %v", place, err)
		}
	}
}

// nothing is a core that answers each request without a value.
type nothing struct{ load }

func (nothing) Get(context.Context, spec.StoreKeyWire) (spec.StoreValueWire, error) {
	return spec.StoreValueWire{}, nil
}

func TestAMachineWithoutTheSectionBuildsWithTheDefaults(t *testing.T) {
	if got, err := optionsOf(t.Context(), nothing{}); err != nil || !reflect.DeepEqual(got, options{}) {
		t.Errorf("got %+v, %v", got, err)
	}
}

// halfCore answers what a build asks for, but the one request that is named fails, or its answer has no value.
type halfCore struct {
	load
	dir, fails string
}

func (c halfCore) Get(_ context.Context, key spec.StoreKeyWire) (spec.StoreValueWire, error) {
	content := spec.Base64("")
	name, value := "content", spec.StoreValueWire{Content: &content}
	switch {
	case key.Artifact != "":
		name, value = "artifact", spec.StoreValueWire{Artifact: spec.Directory(c.dir)}
	case key.HostPath != "":
		name, value = "host_path", spec.StoreValueWire{HostPath: spec.Directory(c.dir)}
	case key.Config != nil:
		name, value = "config", spec.StoreValueWire{}
	}
	switch c.fails {
	case name:
		return spec.StoreValueWire{}, callerror.Errorf("unavailable", "no %s", name)
	case "no value of " + name:
		return spec.StoreValueWire{}, nil
	}
	return value, nil
}

// TestABuildEndsWithWhatItIsMissing before a daemon starts, and leaves nothing on the disk.
func TestABuildEndsWithWhatItIsMissing(t *testing.T) {
	in := spec.BuildInput{Identity: "box", Form: "image", Start: spec.WireArtifactRef{Form: "image", Digest: "sha256:1"},
		Ir: actions(t, `[{"file":{"path":"/a","copy":"`+copied+`"}}]`)}
	for fails, want := range map[string]string{
		"artifact":            "unavailable: no artifact",
		"host_path":           "unavailable: no host_path",
		"config":              "unavailable: no config",
		"content":             "action 1, file: unavailable: no content",
		"no value of content": "action 1, file: not_found: the store has no content " + copied,
		"the start artifact":  "invalid: the start artifact: open ",
		"disk":                "internal: mkdir ",
		"box":                 `invalid: no node is named "box"`,
	} {
		c := halfCore{fails: fails, dir: t.TempDir(), load: load{
			"box": `{"oci":"debian","os":"debian"}`, "debian": `{"package_manager":"apt","init":{"container":"i"}}`, "i": `{}`,
		}}
		delete(c.load, fails)
		if fails == "disk" {
			c.dir = filepath.Join(c.dir, "file")
			if err := os.WriteFile(c.dir, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := image(t.Context(), c, in); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", fails, err, want)
		}
		err := filepath.WalkDir(c.dir, func(at string, _ os.DirEntry, err error) error {
			if strings.HasPrefix(filepath.Base(at), "build-") {
				t.Errorf("%s: %s is left", fails, at)
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

func TestTheDaemonGetsItsOwnSettings(t *testing.T) {
	got, err := optionsOf(t.Context(), machine{section: spec.Opaque{"daemon": map[string]any{
		"worker": map[string]any{"oci": map[string]any{"snapshotter": "native", "noProcessSandbox": true, "gc": false, "reservedSpace": "1GB", "maxUsedSpace": "2GB", "minFreeSpace": "3GB"}},
		"dns":    map[string]any{"nameservers": []any{"1.1.1.1"}},
		"system": map[string]any{"count": 2.0, "part": 0.5},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	d := got.daemon
	if d.Snapshotter != "native" || !d.NoProcessSandbox || !d.GCDisabled || d.GCReservedSpace != "1GB" || d.GCMaxUsedSpace != "2GB" || d.GCMinFreeSpace != "3GB" {
		t.Errorf("got %+v", d)
	}
	for _, line := range []string{"[dns]\nnameservers = ['1.1.1.1']\n", "count = 2\n", "part = 0.5\n"} {
		if !strings.Contains(d.Extra, line) {
			t.Errorf("got %s\nwant the line %s", d.Extra, line)
		}
	}
	_, err = optionsOf(t.Context(), machine{section: spec.Opaque{"daemon": map[string]any{"worker": map[string]any{"oci": map[string]any{"max-parallelism": 3.0}}}}})
	if err == nil || !strings.Contains(err.Error(), `unknown field "max-parallelism"`) {
		t.Errorf("a setting that would be lost: got %v", err)
	}
}

func TestAKeyIsReadWhole(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			_, _ = w.Write(make([]byte, maxKey))
		case "/cut":
			w.Header().Set("Content-Length", "2")
			_, _ = w.Write([]byte("k"))
		case "/long":
			_, _ = w.Write(make([]byte, maxKey+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	gone := httptest.NewServer(nil)
	gone.Close()
	if key, err := fetch(t.Context(), server.URL+"/key"); err != nil || len(key) != maxKey {
		t.Errorf("got %d bytes, %v", len(key), err)
	}
	for address, want := range map[string]string{
		server.URL + "/long": fmt.Sprintf("invalid: %s/long is no key: it has more than %d bytes", server.URL, maxKey),
		server.URL + "/none": "unavailable: " + server.URL + "/none answers 404 Not Found",
		server.URL + "/cut":  "unavailable: " + server.URL + "/cut: unexpected EOF",
		gone.URL:             "unavailable: Get ",
		"://":                "invalid: parse ",
	} {
		if _, err := fetch(t.Context(), address); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: got %v, want %s", address, err, want)
		}
	}
}

func TestAStartArtifactIsOneImage(t *testing.T) {
	for manifests, count := range map[string]int{``: 0, `{"digest":"sha256:1"},{"digest":"sha256:2"}`: 2} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "index.json"), []byte(`{"manifests":[`+manifests+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := imageIn(dir); err == nil || err.Error() != fmt.Sprintf("it holds %d images, not one", count) {
			t.Errorf("%d images: got %v", count, err)
		}
	}
}

func TestAStartArtifactNamesItsPlatform(t *testing.T) {
	for config, want := range map[string]string{
		`{"os":"linux","architecture":"amd64"}`:              "linux/amd64",
		`{"os":"linux","architecture":"arm","variant":"v7"}`: "linux/arm/v7",
	} {
		dir := t.TempDir()
		for name, text := range map[string]string{
			"index.json": `{"manifests":[{"digest":"sha256:1"}]}`, "blobs/sha256/1": `{"config":{"digest":"sha256:2"}}`, "blobs/sha256/2": config,
		} {
			at := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if digest, platform, err := imageIn(dir); err != nil || digest != "sha256:1" || platform != want {
			t.Errorf("got %s, %s, %v, want %s", digest, platform, err, want)
		}
		for _, name := range []string{"blobs/sha256/2", "blobs/sha256/1"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if _, _, err := imageIn(dir); err == nil || !strings.Contains(err.Error(), name) {
				t.Errorf("without %s: got %v", name, err)
			}
		}
	}
}

func TestAFailureSaysItsEndInWholeLines(t *testing.T) {
	if got := end("short"); got != "short" {
		t.Errorf("got %q", got)
	}
	line := strings.Repeat("x", 99) + "\n"
	if got := end(strings.Repeat(line, 50) + "the reason"); got != strings.Repeat(line, 39)+"the reason" {
		t.Errorf("got %d bytes: %q", len(got), got)
	}
}
