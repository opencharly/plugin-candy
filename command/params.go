package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/schemaparams"
)

const paramsUsage = `       charly candy params <candy> [--check]
       charly candy params --schema <dir> --pkg <package> --out <file> [--check]

params writes params/cue_types_gen.go from schema/*.cue, both beside the document of the
candy. --check writes nothing, and fails when the file is not what the schema generates.`

// params generates the Go types of a CUE schema: of a candy's, or of the one the flags name.
func params(ctx context.Context, c sdk.Command, args []string) error {
	var name, schema, pkg, out string
	var check bool
	flags := map[string]*string{"--schema": &schema, "--pkg": &pkg, "--out": &out}
	for i := 0; i < len(args); i++ {
		value, takes := flags[args[i]]
		switch {
		case args[i] == "--check":
			check = true
		case takes && i+1 < len(args):
			i++
			*value = args[i]
		case takes, name != "", strings.HasPrefix(args[i], "-"):
			return fmt.Errorf("candy params: %q is not what the command takes\n%s", args[i], usage())
		default:
			name = args[i]
		}
	}
	switch explicit := schema != "" && pkg != "" && out != ""; {
	case name != "" && schema+pkg+out == "":
		d, err := find(ctx, c, name)
		if err != nil {
			return err
		}
		beside := filepath.Dir(d.path())
		schema, pkg, out = filepath.Join(beside, "schema"), "params", filepath.Join(beside, "params", "cue_types_gen.go")
	case name == "" && explicit:
		schema, out = within(c.Directory, schema), within(c.Directory, out)
	default:
		return errors.New(usage())
	}

	generated, err := schemaparams.Generate(schema, pkg)
	if err != nil {
		return err
	}
	file := shown(c.Directory, out)
	written, err := os.ReadFile(out)
	switch {
	case err == nil && bytes.Equal(written, generated):
		return say(c.Stdout, "%s is current", file)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	case check:
		return fmt.Errorf("%s is not what %s generates; run the command without --check", file, shown(c.Directory, schema))
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, generated, 0o644); err != nil {
		return err
	}
	return say(c.Stdout, "wrote %s", file)
}

// within is the path the person typed, which is relative to the directory they typed it in (D-CANDYBOX-7).
func within(directory, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(directory, path)
}

// shown is the path as the person would type it.
func shown(directory, path string) string {
	if relative, err := filepath.Rel(directory, path); err == nil {
		return relative
	}
	return path
}
