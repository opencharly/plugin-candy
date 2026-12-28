package candy

import (
	"io/fs"
	"os"
	"testing"

	"cuelang.org/go/cue"

	"github.com/opencharly/spec/schemacompose"
)

// document is what core composes from the registry (D-SCH-12), with the rows of the types spec ships. An
// inner candy never has the name of a kind, here for the two of a deployment, or of a candy's field.
const document = `package document

import (
	"strings"

	_candy "github.com/opencharly/plugin-candy/schema"
	"github.com/opencharly/spec/schema"
)

node: candy: _candy.#Candy
command: candy: _candy.#CandySubcommand
content: _candy.#ContentFields
section: candy: _candy.#CandySection
_candyField: ["description", "from", "step", "on", "require", "need", "use", "provide", "package", "os_override", "file", "package_repo", "path_append", "var", "service", "user", "mount", "export", "alias", "module", "packaging", "default", "platform", "build_with", "entrypoint", "tag", "capture"]
#InnerCandyName: schema.#Name & !~"^(\(strings.Join(_candyField, "|"))|pod|vm)$"
#Need: {for t, c in schema._capability if c.need != _|_ {
	(t)?: {[c.key]: {c.need..., if c.lease {schema.#LeaseFields...}}}
}}
#Use: {for t, c in schema._capability if c.use != _|_ {
	(t)?: {[c.key]: {c.use..., if c.lease {schema.#LeaseFields...}}}
}}
#Provide: {for t, c in schema._capability if c.provide != _|_ {(t)?: {[c.key]: c.provide}}}
#Step: or([for _, a in schema.#StepAlt {a}])
#DeploymentStep: or([for _, a in schema.#DeploymentStepAlt {a}])
#LabelStep: or([for _, a in schema.#LabelStepAlt {a}])
#BuildManager: or([for w, r in schema._manager if r.time == "build" {w}])
#PackageManager: or(schema._packageManagerWord)
#DriverWord: or(schema._driverWord)
`

func TestTheSchemaTakesACandyABoxAndTheCommandAndNothingElse(t *testing.T) {
	composed, err := schemacompose.ComposeDocument(nil, document, map[string]fs.FS{
		"github.com/opencharly/plugin-candy": os.DirFS("."),
	})
	if err != nil {
		t.Fatal(err)
	}
	for table, cases := range map[string]map[string]bool{
		"node": {
			`{"description":"d"}`: true,
			`{}`:                  false,
			`{"description":"d","package":["curl","npm:typescript",{"name":"pip:mdformat","config":{"a":1}}]}`:          true,
			`{"description":"d","package":["curl","curl"]}`:                                                             false,
			`{"description":"d","package":["pip:demo",{"name":"pip:demo","config":{"test":true}}]}`:                     false,
			`{"description":"d","var":{"HOME":"/srv"}}`:                                                                 false,
			`{"description":"d","package":{"curl":{}}}`:                                                                 false,
			`{"description":"d","mount":{"data":{"path":"~/data"}},"export":{"key":{"path":"/etc/key","mode":"0600"}}}`: true,
			`{"description":"d","mount":{"data":{"path":"data"}}}`:                                                      false,
			`{"description":"d","mount":{"data":{"path":"/data","lease":"none"}}}`:                                      false,
			`{"description":"d","export":{"key":{"path":"key"}}}`:                                                       false,
			`{"description":"d","os_override":{"debian":{"package":["fd-find"]}}}`:                                      true,
			`{"description":"d","os_override":{"debian":{"description":"d"}}}`:                                          false,
			`{"description":"d","var":{"VERSION":"1"}}`:                                                                 true,
			`{"description":"d","var":{"version":"1"}}`:                                                                 false,
			`{"description":"d","step":[{"check":"it runs","command":"true"}]}`:                                         true,
			`{"description":"d","step":[{"check":"it runs","command":"true","scope":"user"}]}`:                          false,
			`{"description":"d","on":[{"host":{}},{"node":"shell"}]}`:                                                   true,
			`{"description":"d","on":[{"host":{}},{"host":{}}]}`:                                                        false,
			`{"description":"d","provide":{"endpoint":{"web":{"port":8080}}}}`:                                          true,
			`{"description":"d","provide":{"gpu":{"nvidia":{}}}}`:                                                       false,
			`{"description":"d","provide":{"no_such_type":{"a":{}}}}`:                                                   false,
			`{"description":"d","need":{"parameter":{"size":{"one_of":["small","large"]}}}}`:                            true,
			`{"description":"d","need":{"parameter":{"size":{}}}}`:                                                      false,
			`{"description":"d","use":{"parameter":{"size":{"one_of":["small"],"default":"small"}}}}`:                   true,
			`{"description":"d","use":{"parameter":{"size":{"default":"small"}}}}`:                                      false,
			`{"description":"d","security":{"privileged":true}}`:                                                        false,

			// A box is a candy with `from:`, and only a box has the settings of a build.
			`{"description":"d","from":"fedora","platform":["amd64","arm64"],"build_with":{"pixi":"builder"},"entrypoint":["sh"],"tag":"v1","capture":"process"}`: true,
			`{"description":"d","platform":["amd64"]}`:                                 false,
			`{"description":"d","tag":"v1"}`:                                           false,
			`{"description":"d","from":"fedora","platform":["amd64","amd64"]}`:         false,
			`{"description":"d","from":"fedora","platform":["linux/amd64"]}`:           false,
			`{"description":"d","from":"fedora","build_with":{"helm":"builder"}}`:      false,
			`{"description":"d","from":"fedora","tag":"-v1"}`:                          false,
			`{"description":"d","from":"fedora","capture":"disk"}`:                     false,
			`{"description":"d","from":"fedora","capture":"exclusive"}`:                false, // a word of another table
			`{"description":"d","from":"fedora","capture":1}`:                          false,
			`{"description":"d","mount":{"data":{"path":"/data","lease":"shared"}}}`:   true,
			`{"description":"d","mount":{"data":{"path":"/data","lease":"process"}}}`:  false,
			`{"description":"d","mount":{"data":{"path":"/data","lease":["shared"]}}}`: false,
			`{"description":"d","base":"fedora"}`:                                      false,

			// An inner candy has the fields of a candy and never those of a box.
			`{"description":"d","jq":{"description":"i","package":["jq"],"deep":{"description":"j"}}}`: true,
			`{"description":"d","jq":{"package":["jq"]}}`:                                              false,
			`{"description":"d","jq":{"description":"i","from":"fedora"}}`:                             false,
			`{"description":"d","jq":{"description":"i","tag":"v1"}}`:                                  false,
			`{"description":"d","vm":{"description":"i"}}`:                                             false,

			// The candy of a plugin (D-PLUG-1).
			`{"description":"d","module":"github.com/o/plugin-lamp","provide":{"kind":{"lamp":{}},"subcommand":{"lamp":{}}}}`: true,
			`{"description":"d","module":"plugin-lamp"}`:                                             false,
			`{"description":"d","module":"github.com/o/plugin-lamp","provide":{"role":{"lamp":{}}}}`: false,
			`{"description":"d","module":"github.com/o/plugin-lamp","provide":{"kind":{"Lamp":{}}}}`: false,
			`{"description":"d","module":"github.com/o/plugin-lamp","provide":{"kind":["lamp"]}}`:    false,
			`{"description":"d","plugin":{"providers":["kind:lamp"]}}`:                               false,
		},
		"command": {
			`{"args":["set","web","description","d"]}`: true,
			`{"args":[]}`:            true,
			`{}`:                     false,
			`{"args":"set"}`:         false,
			`{"args":["set"],"a":1}`: false,
		},
		"section": {
			`{}`: true,
			`{"action_concurrency":"auto","action_concurrency_limit":8,"context_ignore":["*.log"],"cache":"ci","daemon":{"dns":{"nameservers":["1.1.1.1"]}}}`: true,
			`{"action_concurrency":4}`:      true,
			`{"action_concurrency":"many"}`: false,
			`{"cache":"disk"}`:              false,
			`{"daemon":"dns"}`:              false,
			`{"concurrency":2}`:             false, // it is the section of the kind that builds many boxes
		},
	} {
		def := composed.Value.LookupPath(cue.ParsePath(table + ".candy"))
		if err := def.Err(); err != nil {
			t.Fatal(err)
		}
		for body, valid := range cases {
			err := def.Unify(composed.Ctx.CompileString(body)).Validate(cue.Concrete(true))
			if (err == nil) != valid {
				t.Errorf("%s %s: %v, want valid=%v", table, body, err, valid)
			}
		}
	}
}

func TestContentFieldsClosed(t *testing.T) {
	composed, err := schemacompose.ComposeDocument(nil, document, map[string]fs.FS{"github.com/opencharly/plugin-candy": os.DirFS(".")})
	if err != nil {
		t.Fatal(err)
	}
	def := composed.Value.LookupPath(cue.ParsePath("content"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]bool{`{}`: true, `{"require":["base"]}`: true, `{"require":["base","base"]}`: false, `{"require":"base"}`: false, `{"from":"base"}`: false, `{"description":"d"}`: false} {
		err := def.Unify(composed.Ctx.CompileString(body)).Validate(cue.Concrete(true))
		if (err == nil) != want {
			t.Errorf("%s: %v, want valid=%v", body, err, want)
		}
	}
}
