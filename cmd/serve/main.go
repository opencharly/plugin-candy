// Command serve runs the plugin as a process of its own, on the descriptors core hands it.
package main

import (
	candy "github.com/opencharly/plugin-candy"
	"github.com/opencharly/spec/transport"
)

func main() { transport.Serve(candy.NewServer()) }
