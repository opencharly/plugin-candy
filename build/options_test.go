package build

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	for _, place := range []string{"image", "registry", "ci"} {
		if _, err := optionsOf(t.Context(), machine{section: spec.Opaque{"cache": place}}); err == nil || !strings.Contains(err.Error(), `cannot be kept in "`+place+`" yet`) {
			t.Errorf("%s: got %v", place, err)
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
		case "/long":
			_, _ = w.Write(make([]byte, maxKey+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	if key, err := fetch(t.Context(), server.URL+"/key"); err != nil || len(key) != maxKey {
		t.Errorf("got %d bytes, %v", len(key), err)
	}
	for path, want := range map[string]error{
		"/long": callerror.Errorf("invalid", "%s/long is no key: it has more than %d bytes", server.URL, maxKey),
		"/none": callerror.Errorf("unavailable", "%s/none answers 404 Not Found", server.URL),
	} {
		if _, err := fetch(t.Context(), server.URL+path); err == nil || err.Error() != want.Error() {
			t.Errorf("%s: got %v, want %v", path, err, want)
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

func TestAFailureSaysItsEndInWholeLines(t *testing.T) {
	if got := end("short"); got != "short" {
		t.Errorf("got %q", got)
	}
	line := strings.Repeat("x", 99) + "\n"
	if got := end(strings.Repeat(line, 50) + "the reason"); got != strings.Repeat(line, 39)+"the reason" {
		t.Errorf("got %d bytes: %q", len(got), got)
	}
}
