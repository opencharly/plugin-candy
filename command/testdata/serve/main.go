// Command serve is a plugin that serves `charly candy` alone.
package main

import (
	"github.com/opencharly/plugin-candy/command"
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
)

type server struct{ pb.UnimplementedCharlyServer }

func (server) Run(stream pb.Charly_RunServer) error { return command.Serve(stream) }

func main() { sdk.Serve(server{}) }
