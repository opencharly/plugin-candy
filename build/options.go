package build

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"runtime"

	"github.com/pelletier/go-toml/v2"

	"github.com/opencharly/plugin-candy/params"
	"github.com/opencharly/sdk/buildkitdrive"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// options is how this machine builds.
type options struct {
	daemon  buildkitdrive.DaemonOptions
	noCache bool
}

// optionsOf reads the section `candy` of the local document (D-STORE-15). Its `context_ignore` needs no code: a build
// context has the files an action names by digest (D-IR-9), and no other.
func optionsOf(ctx context.Context, core Core) (options, error) {
	var o options
	got, err := core.Get(ctx, spec.StoreKeyWire{Config: &struct{}{}})
	if err != nil || got.Config == nil {
		return o, err
	}
	var section params.CandySection
	if err := decode(map[string]any(*got.Config), &section); err != nil {
		return o, err
	}
	switch at := section.Action_concurrency.(type) {
	case float64:
		o.daemon.MaxParallelism = int(at)
	case string: // auto
		o.daemon.MaxParallelism = runtime.NumCPU()
		if limit := int(section.Action_concurrency_limit); limit > 0 {
			o.daemon.MaxParallelism = min(o.daemon.MaxParallelism, limit)
		}
	}
	switch section.Cache {
	case "": // the daemon keeps it
	case "none":
		o.noCache = true
	default:
		return o, callerror.Errorf("unavailable", "the build cache cannot be kept in %q yet", section.Cache)
	}
	return o, daemonOf(section.Daemon, &o.daemon)
}

// daemonOf takes over the build daemon's own settings, which have the names of its configuration file. The table
// `worker.oci` is the one the sdk writes, so each of its settings is an option there; every other table is added.
func daemonOf(own map[string]any, to *buildkitdrive.DaemonOptions) error {
	if len(own) == 0 {
		return nil
	}
	var worker struct {
		Oci struct {
			Snapshotter, ReservedSpace, MaxUsedSpace, MinFreeSpace string
			NoProcessSandbox                                       bool
			Gc                                                     *bool
		}
	}
	tables := map[string]any{}
	for name, table := range own {
		if name != "worker" {
			tables[name] = whole(table)
			continue
		}
		written, err := json.Marshal(table)
		if err != nil {
			return err
		}
		in := json.NewDecoder(bytes.NewReader(written))
		in.DisallowUnknownFields()
		if err := in.Decode(&worker); err != nil {
			return callerror.Errorf("invalid", "`daemon` of the section `candy`, worker: %s", err)
		}
	}
	extra, err := toml.Marshal(tables)
	if err != nil {
		return callerror.Errorf("invalid", "`daemon` of the section `candy`: %s", err)
	}
	oci := worker.Oci
	to.Snapshotter, to.NoProcessSandbox, to.GCDisabled = oci.Snapshotter, oci.NoProcessSandbox, oci.Gc != nil && !*oci.Gc
	to.GCReservedSpace, to.GCMaxUsedSpace, to.GCMinFreeSpace = oci.ReservedSpace, oci.MaxUsedSpace, oci.MinFreeSpace
	to.Extra = string(extra)
	return nil
}

// whole gives the numbers without a fraction back as such: JSON has one kind of number, and the daemon's file has two.
func whole(value any) any {
	switch v := value.(type) {
	case float64:
		if v == math.Trunc(v) {
			return int64(v)
		}
	case map[string]any:
		for name, one := range v {
			v[name] = whole(one)
		}
	case []any:
		for i, one := range v {
			v[i] = whole(one)
		}
	}
	return value
}
