package candy

import (
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/spec"
)

func TestTheRepositorySaysWhatThePluginDescribes(t *testing.T) {
	plugintest.Repository(t, plugintest.Start(t, "./cmd/serve", nil))
}

// TestACandyResolvesToWhatItsAuthorWrote: the running plugin takes a valid candy and refuses a field that
// is none.
func TestACandyResolvesToWhatItsAuthorWrote(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	in := spec.NodeInput{Identity: "tool", Body: spec.Opaque{"description": "d", "package": []any{"jq"}}, Reference: map[string]spec.Resolved{}}
	got, failed := plugintest.Resolve(t.Context(), t, plugin, "candy", in)
	if failed != "" || got.Value["description"] != "d" || got.Digest == "" {
		t.Errorf("%+v, %q", got, failed)
	}
	in.Body["packages"] = []any{"jq"}
	if got, failed := plugintest.Resolve(t.Context(), t, plugin, "candy", in); !strings.Contains(failed, "packages") {
		t.Errorf("a field that is none: %+v, %q", got, failed)
	}
}

// TestTheRunningPluginHoldsACandyToItsRules: `validate` of the kind reaches the rules of package validate.
func TestTheRunningPluginHoldsACandyToItsRules(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	in := spec.ValidateInput{Identity: "tool", Body: spec.Opaque{"description": "d"}, Reference: map[string]spec.Ref{}, Repo_root: "/repo", Node: map[string]spec.KindNode{}, Stack: map[string][]spec.Ref{}}
	got, failed := plugintest.Validate(t.Context(), t, plugin, "candy", in)
	if failed != "" || len(got) != 1 || !strings.Contains(got[0].Message, "D-CANDYBOX-3") {
		t.Errorf("%+v, %q", got, failed)
	}
	in.Body["package"] = []any{"jq"}
	if got, failed := plugintest.Validate(t.Context(), t, plugin, "candy", in); failed != "" || len(got) != 0 {
		t.Errorf("a valid candy: %+v, %q", got, failed)
	}
}
