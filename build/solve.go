package build

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/opencharly/sdk/buildkitdrive"
	"github.com/opencharly/spec/callerror"
)

// solve builds the image that w wrote on the image in the directory start, and writes it into the directory layout.
func solve(ctx context.Context, place buildkitdrive.Place, options buildkitdrive.DaemonOptions, w *writer, start, layout string) error {
	digest, platform, err := imageIn(start)
	if err != nil {
		return callerror.Errorf("invalid", "the start artifact: %s", err)
	}
	file := filepath.Join(filepath.Dir(w.dir), "Containerfile")
	if err := os.WriteFile(file, w.text.Bytes(), 0o600); err != nil {
		return callerror.Errorf("internal", "%s", err)
	}
	daemon, err := place.Ensure(ctx, options)
	if err != nil {
		return callerror.Errorf("unavailable", "%s", err)
	}
	args, err := buildkitdrive.Build{
		Containerfile: file, Context: w.dir, Addr: daemon.Addr(), Platforms: []string{platform},
		OCILayouts: []buildkitdrive.OCILayout{{ID: "start", Dir: start, Digest: digest}},
	}.DirArgs(layout)
	if err != nil {
		return callerror.Errorf("internal", "%s", err)
	}
	said, err := place.Run(ctx, "buildctl", args...)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return callerror.Errorf("internal", "the build failed:\n%s", end(said))
	}
	return nil
}

// end is the end of what a failed build said, in whole lines: that is where the failure is.
func end(said string) string {
	const most = 4000
	if len(said) <= most {
		return said
	}
	said = said[len(said)-most:]
	return said[strings.Index(said, "\n")+1:]
}

// imageIn names the one image of an OCI Image Layout, and its platform.
func imageIn(dir string) (digest, platform string, err error) {
	type descriptor struct{ Digest string }
	var index struct{ Manifests []descriptor }
	var manifest struct{ Config descriptor }
	var config struct{ OS, Architecture, Variant string }
	if err := readJSON(filepath.Join(dir, "index.json"), &index); err != nil {
		return "", "", err
	}
	if len(index.Manifests) != 1 {
		return "", "", fmt.Errorf("it holds %d images, not one", len(index.Manifests))
	}
	digest = index.Manifests[0].Digest
	if err := readJSON(blob(dir, digest), &manifest); err != nil {
		return "", "", err
	}
	if err := readJSON(blob(dir, manifest.Config.Digest), &config); err != nil {
		return "", "", err
	}
	platform = config.OS + "/" + config.Architecture
	if config.Variant != "" {
		platform += "/" + config.Variant
	}
	return digest, platform, nil
}

func blob(dir, digest string) string {
	return filepath.Join(dir, "blobs", strings.Replace(digest, ":", string(filepath.Separator), 1))
}

func readJSON(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}
