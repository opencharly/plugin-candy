// Package build makes an artifact of a start artifact and the IR of a stack: the `build` of the kind `candy`
// (DESIGN's heading "Stages").
package build

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/opencharly/plugin-candy/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/buildkitdrive"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// Core is what a build asks core for (D-PROTO-13).
type Core interface {
	Get(context.Context, spec.StoreKeyWire) (spec.StoreValueWire, error)
	Put(context.Context, spec.PutInputWire) (spec.PutOutput, error)
	Project(context.Context, string) (spec.Resolved, error)
}

// Image is the Builder of the kind: it writes the IR as a Containerfile, and builds it on the start artifact.
func Image(ctx context.Context, core *sdk.Executor, in spec.BuildInput) (spec.WireArtifactRef, error) {
	return image(ctx, core, in)
}

func image(ctx context.Context, core Core, in spec.BuildInput) (made spec.WireArtifactRef, err error) {
	if in.Form != "image" || in.Start.Form != "image" {
		return made, callerror.Errorf("unavailable", "no artifact of the form %s can be built from one of the form %s yet", in.Form, in.Start.Form)
	}
	sys, err := systemOf(ctx, core, in.Identity)
	if err != nil {
		return made, err
	}
	start, err := core.Get(ctx, spec.StoreKeyWire{Artifact: in.Start.Digest})
	if err != nil {
		return made, err
	}
	place, err := placeOf(ctx, core)
	if err != nil {
		return made, err
	}
	options, err := optionsOf(ctx, core)
	if err != nil {
		return made, err
	}
	if err := os.MkdirAll(place.StateRoot(), 0o755); err != nil {
		return made, callerror.Errorf("internal", "%s", err)
	}
	work, err := os.MkdirTemp(place.StateRoot(), "build-") // on the disk of the daemon, because an image can be large
	if err != nil {
		return made, callerror.Errorf("internal", "%s", err)
	}
	defer func() {
		if gone := os.RemoveAll(work); err == nil && gone != nil {
			err = callerror.Errorf("internal", "%s", gone)
		}
	}()
	w := &writer{system: sys, dir: filepath.Join(work, "context"), key: fetch, content: func(ctx context.Context, digest spec.Digest) ([]byte, error) {
		got, err := core.Get(ctx, spec.StoreKeyWire{Content: digest})
		if err != nil {
			return nil, err
		}
		if got.Content == nil {
			return nil, callerror.Errorf("not_found", "the store has no content %s", digest)
		}
		return base64.StdEncoding.DecodeString(string(*got.Content))
	}}
	if err := os.Mkdir(w.dir, 0o700); err != nil {
		return made, callerror.Errorf("internal", "%s", err)
	}
	if err := w.write(ctx, in.Ir); err != nil {
		return made, err
	}
	layout := filepath.Join(work, "image")
	if err := solve(ctx, place, options, w, string(start.Artifact), layout); err != nil {
		return made, err
	}
	put, err := core.Put(ctx, spec.PutInputWire{Artifact: spec.Directory(layout)})
	if err != nil {
		return made, err
	}
	return spec.WireArtifactRef{Form: in.Form, Digest: put.Digest}, nil
}

// placeOf asks core for the directories a build runs in: a plugin has an empty environment (D-PROTO-2, D-PROTO-24).
func placeOf(ctx context.Context, core Core) (buildkitdrive.Place, error) {
	var place buildkitdrive.Place
	for path, to := range map[spec.HostPath]*string{"~/": &place.Home, "$CHARLY_CACHE_HOME": &place.Cache, "$CHARLY_RUNTIME_DIR": &place.Runtime} {
		got, err := core.Get(ctx, spec.StoreKeyWire{HostPath: path})
		if err != nil {
			return place, err
		}
		*to = string(got.HostPath)
	}
	return place, nil
}

// optionsOf reads the section `candy` of the local document (D-STORE-15).
func optionsOf(ctx context.Context, core Core) (buildkitdrive.DaemonOptions, error) {
	var options buildkitdrive.DaemonOptions
	got, err := core.Get(ctx, spec.StoreKeyWire{Config: &struct{}{}})
	if err != nil || got.Config == nil {
		return options, err
	}
	var section params.CandySection
	if err := decode(map[string]any(*got.Config), &section); err != nil {
		return options, err
	}
	switch at := section.Action_concurrency.(type) {
	case float64:
		options.MaxParallelism = int(at)
	case string: // auto
		options.MaxParallelism = runtime.NumCPU()
		if limit := int(section.Action_concurrency_limit); limit > 0 {
			options.MaxParallelism = min(options.MaxParallelism, limit)
		}
	}
	return options, nil
}

// maxKey is more than any key of a package repository has.
const maxKey = 1 << 20

func fetch(ctx context.Context, address string) (key []byte, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, callerror.Errorf("invalid", "%s", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, callerror.Errorf("unavailable", "%s", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, callerror.Errorf("unavailable", "%s answers %s", address, response.Status)
	}
	if key, err = io.ReadAll(io.LimitReader(response.Body, maxKey+1)); err != nil {
		return nil, callerror.Errorf("unavailable", "%s: %s", address, err)
	}
	if len(key) > maxKey {
		return nil, callerror.Errorf("invalid", "%s is no key: it has more than %d bytes", address, maxKey)
	}
	return key, nil
}
