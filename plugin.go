// Package candy serves the kind `candy` and the command `charly candy` (D-CANDYBOX-1, D-CANDYBOX-7).
package candy

import (
	"embed"

	"github.com/opencharly/plugin-candy/build"
	"github.com/opencharly/plugin-candy/command"
	"github.com/opencharly/plugin-candy/validate"
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed schema cue.mod
var schema embed.FS

type server struct {
	*sdk.Meta
	*sdk.KindRow
	*sdk.BuildRow
}

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	row := sdk.NewKindRow(schema, "schema", map[string]sdk.KindRules{"candy": validate.Candy})
	d := spec.DescribeOutput{Module: "github.com/opencharly/plugin-candy"}
	d.Method.Kind = row.Method()
	d.Method.Kind["candy"] = append(d.Method.Kind["candy"], "build")
	d.Method.Subcommand = map[string][]spec.Word{"candy": {"run"}}
	return server{sdk.NewMeta(d), row, sdk.NewBuildRow(build.Image)}
}

// Run answers the `run` row of the command.
func (server) Run(stream pb.Charly_RunServer) error { return command.Serve(stream) }
