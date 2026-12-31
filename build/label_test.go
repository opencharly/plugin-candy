package build

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// layoutOf writes a layout of one image. Its manifest and its config name what is in them.
func layoutOf(t *testing.T, config string) string {
	t.Helper()
	dir := t.TempDir()
	put := func(text string) string {
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
		at := filepath.Join(dir, "blobs", "sha256", digest)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf(`"digest":"sha256:%s","size":%d`, digest, len(text))
	}
	index := `{"schemaVersion":2,"manifests":[{"mediaType":"m",` + put(`{"config":{"mediaType":"c",`+put(config)+`},"layers":[{"digest":"sha256:1"}]}`) + `,"annotations":{"a":"b"}}]}`
	if err := os.WriteFile(filepath.Join(dir, "index.json"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestAnImageHasTheLabelsOfItsBoxAlone: those of the image it starts from say what that one is (D-CANDYBOX-4). Every other
// thing the image says stays, and every blob is what its name says.
func TestAnImageHasTheLabelsOfItsBoxAlone(t *testing.T) {
	labels := spec.Labels{Box: "web", Os: "debian", Rev: "0123456789012345678901234567890123456789"}
	const words = `"ai.opencharly.box":"\"web\"","ai.opencharly.os":"\"debian\"","ai.opencharly.rev":"\"0123456789012345678901234567890123456789\""`
	for config, want := range map[string]string{
		`{"os":"linux","config":{"User":"ada","Labels":{"ai.opencharly.tag":"\"v1\"","ai.opencharly.box":"\"base\"","mine":"a"}}}`: `{"config":{"Labels":{` + words + `,"mine":"a"},"User":"ada"},"os":"linux"}`,
		`{"config":{"Labels":null}}`: `{"config":{"Labels":{` + words + `}}}`,
		`{"os":"linux"}`:             `{"config":{"Labels":{` + words + `}},"os":"linux"}`,
	} {
		dir := layoutOf(t, config)
		for range 2 { // the second time it has them
			if err := label(dir, labels); err != nil {
				t.Fatal(err)
			}
		}
		var index struct {
			Manifests []struct {
				MediaType, Digest string
				Size              int
				Annotations       map[string]string
			}
		}
		var manifest struct {
			Config struct {
				MediaType, Digest string
				Size              int
			}
			Layers []any
		}
		if err := readJSON(filepath.Join(dir, "index.json"), &index); err != nil {
			t.Fatal(err)
		}
		image := index.Manifests[0]
		if err := readJSON(blob(dir, image.Digest), &manifest); err != nil {
			t.Fatal(err)
		}
		if image.MediaType != "m" || image.Annotations["a"] != "b" || manifest.Config.MediaType != "c" || len(manifest.Layers) != 1 {
			t.Errorf("%s: the layout says %+v, %+v", config, index, manifest)
		}
		got, err := os.ReadFile(blob(dir, manifest.Config.Digest))
		if err != nil || string(got) != want {
			t.Errorf("%s became\n%s, %v, want\n%s", config, got, err, want)
		}
		sizes := map[string]int{image.Digest: image.Size, manifest.Config.Digest: manifest.Config.Size}
		blobs, err := filepath.Glob(filepath.Join(dir, "blobs", "sha256", "*"))
		if err != nil || len(blobs) != 2 {
			t.Errorf("%s: it has the blobs %v, %v", config, blobs, err)
		}
		for _, at := range blobs {
			data, err := os.ReadFile(at)
			if err != nil {
				t.Fatal(err)
			}
			if digest := fmt.Sprintf("%x", sha256.Sum256(data)); digest != filepath.Base(at) || sizes["sha256:"+digest] != len(data) {
				t.Errorf("%s: %s has %d bytes of the digest %s", config, at, len(data), digest)
			}
		}
	}
}

func TestALayoutThatCannotBeLabelled(t *testing.T) {
	for name, change := range map[string]func(dir string) error{
		"no such file": func(dir string) error { return os.RemoveAll(filepath.Join(dir, "blobs")) },
		"index.json":   func(dir string) error { return os.Remove(filepath.Join(dir, "index.json")) },
		"holds 0 images, not one": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "index.json"), []byte(`{"manifests":[]}`), 0o600)
		},
	} {
		dir := layoutOf(t, `{}`)
		if err := change(dir); err != nil {
			t.Fatal(err)
		}
		if err := label(dir, spec.Labels{}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("got %v, want %s", err, name)
		}
	}
	for _, config := range []string{`[]`, `{"config":1}`, `{"config":{"Labels":1}}`} {
		if err := label(layoutOf(t, config), spec.Labels{}); err == nil || !strings.Contains(err.Error(), "json: cannot unmarshal") {
			t.Errorf("%s: got %v", config, err)
		}
	}
}
