// Package command is `charly candy`: it changes a candy's document and generates the Go types of a
// plugin from its CUE schema.
package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/sdk/yamledit"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// Serve answers the `run` row of `subcommand:candy`.
func Serve(stream pb.Charly_RunServer) error { return sdk.ServeCommand(stream, "candy", run) }

// format is a package format `add-<word>` adds packages for: the `os` family its packages are
// written for in `os_override`, and the manager that installs them when it is not the family's own.
type format struct{ word, family, manager string }

var formats = []format{
	{word: "rpm", family: "fedora"},
	{word: "deb", family: "debian"},
	{word: "pac", family: "arch"},
	{word: "aur", family: "arch", manager: "aur:"},
}

func usage() string {
	var b strings.Builder
	b.WriteString("usage: charly candy set <candy> <path> <value>\n")
	for _, f := range formats {
		fmt.Fprintf(&b, "       charly candy add-%s <candy> <package>...\n", f.word)
	}
	b.WriteString(paramsUsage)
	return b.String()
}

func run(ctx context.Context, c sdk.Command) error {
	if len(c.Args) == 0 {
		return errors.New(usage())
	}
	if slices.ContainsFunc(c.Args[:min(2, len(c.Args))], func(a string) bool { return a == "-h" || a == "--help" }) {
		_, err := fmt.Fprintln(c.Stdout, usage())
		return err
	}
	word, args := c.Args[0], c.Args[1:]
	switch word {
	case "set":
		if len(args) != 3 {
			return errors.New(usage())
		}
		return set(ctx, c, args[0], args[1], args[2])
	case "params":
		return params(ctx, c, args)
	}
	for _, f := range formats {
		if word == "add-"+f.word {
			if len(args) < 2 {
				return errors.New(usage())
			}
			return add(ctx, c, f, args[0], args[1:])
		}
	}
	return fmt.Errorf("candy: no subcommand %q\n%s", word, usage())
}

func set(ctx context.Context, c sdk.Command, name, path, value string) error {
	d, err := find(ctx, c, name)
	if err != nil {
		return err
	}
	if slices.Contains(strings.Split(path, "."), "") {
		return fmt.Errorf("%q is not the path of a field, such as mount.site.path", path)
	}
	changed, err := d.set(path, value)
	if err != nil {
		return err
	}
	if !changed {
		return say(c.Stdout, "%s: %s of %s is that already", d.file, path, name)
	}
	return say(c.Stdout, "%s: set %s of %s", d.file, path, name)
}

func add(ctx context.Context, c sdk.Command, f format, name string, packages []string) error {
	d, err := find(ctx, c, name)
	if err != nil {
		return err
	}
	path := "os_override." + f.family + ".package"
	tree, err := d.tree()
	if err != nil {
		return err
	}
	list, err := d.list(tree, path)
	if err != nil {
		return err
	}
	var have, added []string
	if list != nil {
		for _, entry := range list.Content {
			if entry.Kind == yaml.MappingNode { // a package with its manager's config
				entry = kit.MappingChild(entry, "name")
			}
			if entry != nil {
				have = append(have, entry.Value)
			}
		}
	}
	for _, p := range packages {
		if p == "" || strings.HasPrefix(p, "-") {
			return fmt.Errorf("%q is not a package", p)
		}
		if p = f.manager + strings.TrimPrefix(p, f.manager); !slices.Contains(have, p) {
			have, added = append(have, p), append(added, p)
		}
	}
	if len(added) == 0 {
		return say(c.Stdout, "%s: %s has each of these packages for %s", d.file, name, f.family)
	}
	if list == nil {
		value, err := yaml.Marshal(added)
		if err != nil {
			return err
		}
		if _, err := d.set(path, string(value)); err != nil {
			return err
		}
	} else if err := d.extend(path, added); err != nil {
		return err
	}
	return say(c.Stdout, "%s: added %s to %s for %s", d.file, strings.Join(added, ", "), name, f.family)
}

func say(w io.Writer, format string, a ...any) error {
	_, err := fmt.Fprintf(w, format+"\n", a...)
	return err
}

// document is the file that writes a candy, and where the candy's body is in it.
type document struct {
	root string // the project's root
	file string // below the root
	data []byte
	keys []string // from the document's root to the body
}

// find asks core where the project's documents write the candy (D-CANDYBOX-7).
func find(ctx context.Context, c sdk.Command, name string) (*document, error) {
	if c.RepoRoot == "" {
		return nil, fmt.Errorf("%s is not in a project: no charly.yml with repo: in it or above it", c.Directory)
	}
	core, err := sdk.ExecutorForInvoke(ctx, "")
	if err != nil {
		return nil, err
	}
	stored, err := core.Get(ctx, spec.StoreKeyWire{Document: &struct{}{}})
	if err != nil {
		return nil, err
	}
	if stored.Document == nil {
		return nil, errors.New("core answered without the project's documents")
	}
	var refused []string
	for _, report := range *stored.Document {
		for _, node := range report.Node {
			if string(node.Name) != name {
				continue
			}
			if node.Kind != "" {
				return nil, fmt.Errorf("%s is a %s, not a candy", name, node.Kind)
			}
			return open(c.RepoRoot, string(report.File), node)
		}
		if report.Error != nil {
			refused = append(refused, fmt.Sprintf("\n%s: %s", report.File, report.Error.Message))
		}
	}
	return nil, fmt.Errorf("the project %s has no candy %s%s", c.RepoRoot, name, strings.Join(refused, ""))
}

// open reads the document, which is below the project's root, also when a part of its path is a link.
func open(root, file string, place spec.NodePlace) (*document, error) {
	project, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	data, err := project.ReadFile(file)
	if err := errors.Join(err, project.Close()); err != nil {
		return nil, err
	}
	d := &document{root: root, file: file, data: data}
	tree, err := d.tree()
	if err != nil {
		return nil, err
	}
	if d.keys = keysTo(tree, int(place.Line), int(place.Column)); d.keys == nil {
		return nil, fmt.Errorf("%s changed since core read it: %s is not at line %d any more", file, place.Name, place.Line)
	}
	return d, nil
}

func (d *document) path() string { return filepath.Join(d.root, d.file) }

func (d *document) tree() (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(d.data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", d.file, err)
	}
	if len(doc.Content) == 0 {
		return nil, fmt.Errorf("%s is empty", d.file)
	}
	return doc.Content[0], nil
}

// keysTo is the keys that lead to the mapping entry whose key is at the line and the column.
func keysTo(n *yaml.Node, line, column int) []string {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if key.Line == line && key.Column == column {
			return []string{key.Value}
		}
		if below := keysTo(value, line, column); below != nil {
			return append([]string{key.Value}, below...)
		}
	}
	return nil
}

// list is the list at the path in the candy, or nil when the candy has none there.
func (d *document) list(tree *yaml.Node, path string) (*yaml.Node, error) {
	n := tree
	for _, key := range slices.Concat(d.keys, strings.Split(path, ".")) {
		if n = kit.MappingChild(n, key); n == nil {
			return nil, nil
		}
	}
	if n.ShortTag() == "!!null" {
		return nil, nil
	}
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s:%d: %s is not a list", d.file, n.Line, path)
	}
	return n, nil
}

// extend adds the values to the list at the path.
func (d *document) extend(path string, values []string) error {
	out, err := yamledit.Edit(d.data, func(tree *yaml.Node) error {
		list, err := d.list(tree, path)
		if err != nil {
			return err
		}
		for _, v := range values {
			list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s: %w", d.file, err)
	}
	return os.WriteFile(d.path(), out, 0o644)
}

// set sets the field of the candy at the path to the value, which is YAML, and says whether that changed the document.
func (d *document) set(path, value string) (bool, error) {
	if err := kit.SetByDotPath(d.path(), strings.Join(d.keys, ".")+"."+path, value); err != nil {
		return false, err
	}
	data, err := os.ReadFile(d.path())
	return string(data) != string(d.data), err
}
