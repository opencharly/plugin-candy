package build

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/opencharly/spec/spec"
)

const labelPrefix = "ai.opencharly."

// label gives the one image of the layout the labels, and takes those of the image it started from away (D-CANDYBOX-4). It
// comes after the build: a Containerfile can remove no label, and no layer depends on them.
func label(layout string, labels spec.Labels) error {
	index := filepath.Join(layout, "index.json")
	var top, manifest, config document
	if err := readJSON(index, &top); err != nil {
		return err
	}
	image, err := top.first("manifests")
	if err != nil {
		return err
	}
	if err := readJSON(blob(layout, image.digest()), &manifest); err != nil {
		return err
	}
	of, err := manifest.within("config")
	if err != nil {
		return err
	}
	if err := readJSON(blob(layout, of.digest()), &config); err != nil {
		return err
	}
	runs, err := config.within("config")
	if err != nil {
		return err
	}
	all, err := runs.within("Labels")
	if err != nil {
		return err
	}
	for name := range all {
		if strings.HasPrefix(name, labelPrefix) {
			delete(all, name)
		}
	}
	var words document
	if err := decode(labels, &words); err != nil {
		return err
	}
	for word, value := range words {
		if all[labelPrefix+word], err = json.Marshal(string(value)); err != nil {
			return err
		}
	}
	runs.set("Labels", all)
	config.set("config", runs)
	if err := of.point(layout, config); err != nil {
		return err
	}
	manifest.set("config", of)
	if err := image.point(layout, manifest); err != nil {
		return err
	}
	top.set("manifests", []document{image})
	data, err := json.Marshal(top)
	if err != nil {
		return err
	}
	return os.WriteFile(index, data, 0o644)
}

// document is a JSON object whose other fields stay as they are.
type document map[string]json.RawMessage

func (d document) within(field string) (document, error) {
	out := document{}
	if len(d[field]) == 0 || string(d[field]) == "null" {
		return out, nil
	}
	return out, json.Unmarshal(d[field], &out)
}

func (d document) first(field string) (document, error) {
	var all []document
	if err := json.Unmarshal(d[field], &all); err != nil {
		return nil, err
	}
	if len(all) != 1 {
		return nil, fmt.Errorf("the layout holds %d images, not one", len(all))
	}
	return all[0], nil
}

// set writes a field. Its value is one read from JSON, which can be written as JSON again.
func (d document) set(field string, value any) { d[field], _ = json.Marshal(value) }

func (d document) digest() string {
	var digest string
	_ = json.Unmarshal(d["digest"], &digest) // one that is no text names no blob
	return digest
}

// point writes a blob in place of the one the descriptor names, and has it name the new one.
func (d document) point(layout string, content document) error {
	data, err := json.Marshal(content)
	if err != nil {
		return err
	}
	old := blob(layout, d.digest())
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	d.set("digest", digest)
	d.set("size", len(data))
	if err := os.WriteFile(blob(layout, digest), data, 0o644); err != nil || old == blob(layout, digest) {
		return err
	}
	return os.Remove(old)
}
