package build

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// system is what the `os` of the stack's source says of the image (D-SRC-2), and what the box itself says.
type system struct {
	manager    spec.PackageManager
	user       string // the box's user; empty where the image has none beside root
	init       string // the name of the init that runs in a container
	format     string // the format of its service files
	unitDir    string
	entrypoint []string // what the box itself writes
	initStart  []string // the command of the init
}

// systemOf follows the `from:` of a node to the source its stack starts from. A reference is written as the node's own
// project names it, and core knows a node of an import under the import's name.
func systemOf(ctx context.Context, core Core, identity spec.Ref) (system, error) {
	var s system
	seen := map[spec.Ref]bool{}
	for at := identity; ; {
		if seen[at] {
			return s, callerror.Errorf("invalid", "%s starts from itself", identity)
		}
		seen[at] = true
		node, err := core.Project(ctx, string(at))
		if err != nil {
			return s, err
		}
		if at == identity { // the image it starts from has its own already
			if err := decode(node.Value["entrypoint"], &s.entrypoint); err != nil {
				return s, fmt.Errorf("the entrypoint of %s: %w", at, err)
			}
		}
		next, _ := node.Value["from"].(string)
		if create, ok := node.Value["create"].(map[string]any); ok {
			next, _ = create["from"].(string)
		}
		if next != "" {
			at = beside(at, next)
			continue
		}
		name, _ := node.Value["os"].(string)
		if name == "" {
			return s, callerror.Errorf("invalid", "%s names no `os`, so nobody can say how software is installed in %s (D-SRC-2)", at, identity)
		}
		return s, s.read(ctx, core, beside(at, name))
	}
}

func (s *system) read(ctx context.Context, core Core, name spec.Ref) error {
	var os spec.Os
	if err := valueOf(ctx, core, name, &os); err != nil {
		return err
	}
	at := beside(name, string(os.Init.Container))
	var init struct {
		Format     string   `json:"format"`
		UnitDir    string   `json:"unit_dir"`
		Entrypoint []string `json:"entrypoint"`
	}
	if err := valueOf(ctx, core, at, &init); err != nil {
		return err
	}
	s.manager, s.user = os.Package_manager, string(os.Base_user)
	s.init, s.format, s.unitDir, s.initStart = string(at), init.Format, init.UnitDir, init.Entrypoint
	return nil
}

func valueOf(ctx context.Context, core Core, name spec.Ref, into any) error {
	node, err := core.Project(ctx, string(name))
	if err != nil {
		return err
	}
	if err := decode(map[string]any(node.Value), into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func decode(value, into any) error {
	written, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(written, into)
}

// beside is what the node at calls name, as the load names it.
func beside(at spec.Ref, name string) spec.Ref {
	if cut := strings.LastIndex(string(at), "."); cut >= 0 {
		return at[:cut+1] + spec.Ref(name)
	}
	return spec.Ref(name)
}
