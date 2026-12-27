package marketplace

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// oldMarket is a marketplace node as the retired schema wrote it: `name`, `families`, `keywords`, `profiles`, a list
// of `mcp_servers` and the `server` map of the later schema.
const oldMarket = `{
	"name": "example-shop", "description": "d", "caption": "Shop", "keeper": "k", "codebase": "o/shop", "license": "MIT",
	"settings": {"source_path": "./plugins"},
	"families": {"build": {"keywords": ["a"], "profiles": ["user"],
		"mcp_servers": [{"name": "one", "type": "stdio", "command": "charly", "args": ["mcp", "serve"]},
			{"name": "two", "type": "http", "url": "https://example.org/mcp"}],
		"server": {"three": {"argv": {"argv": ["tool", "serve"]}}, "four": {"url": {"url": "https://example.org/x"}}, "five": {}}}}
}`

// TestTheMigrationRewritesTheOldFields (D-SCH-5): the fields DESIGN removed or renamed are rewritten, each rewrite is
// named in `change`, and a second run changes nothing.
func TestTheMigrationRewritesTheOldFields(t *testing.T) {
	var body spec.Opaque
	if err := json.Unmarshal([]byte(oldMarket), &body); err != nil {
		t.Fatal(err)
	}
	got, change := migrateBody(body)
	if got["imprint"] != "example-shop" || got["name"] != nil || got["families"] != nil || got["family"] == nil {
		t.Fatalf("the node is %v", got)
	}
	family, _ := got["family"].(map[string]any)
	build, _ := family["build"].(map[string]any)
	if build["bundle"] != "charly-build" {
		t.Errorf("the family's bundle is %v, want charly-build", build["bundle"])
	}
	if _, ok := got["settings"]; ok {
		t.Errorf("the settings stay: %v", got["settings"])
	}
	if build["keyword"] == nil || build["keywords"] != nil || build["profile"] == nil || build["profiles"] != nil {
		t.Errorf("the family is %v, want keyword and profile under their new names", build)
	}
	for _, old := range []string{"mcp_servers", "server"} {
		if _, ok := build[old]; ok {
			t.Errorf("the family keeps %s", old)
		}
	}
	servers, _ := build["mcp_server"].(map[string]any)
	if _, ok := servers["five"]; ok {
		t.Errorf("an empty retired server became %v", servers["five"])
	}
	for name, want := range map[string]string{
		"one":   `{"arg":["mcp","serve"],"command":"charly"}`,
		"two":   `{"url":"https://example.org/mcp"}`,
		"three": `{"arg":["serve"],"command":"tool"}`,
		"four":  `{"url":"https://example.org/x"}`,
	} {
		raw, _ := json.Marshal(servers[name])
		if string(raw) != want {
			t.Errorf("the server %s is %s, want %s", name, raw, want)
		}
	}
	for _, want := range []string{"name -> imprint", "families -> family", "settings.source_path removed", "family.build: bundle = charly-build", "family.build: keywords -> keyword", "family.build: mcp_servers -> mcp_server", "family.build: server -> mcp_server"} {
		if !slices.ContainsFunc(change, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("the change names no %q: %v", want, change)
		}
	}
	again, none := migrateBody(got)
	if len(none) != 0 || !reflect.DeepEqual(again, got) {
		t.Errorf("the second run changed %v: %v", none, again)
	}
}

// TestTheMigrationLeavesANewBodyAlone: a body that has the new fields comes back as it is, with no change.
func TestTheMigrationLeavesANewBodyAlone(t *testing.T) {
	body := spec.Opaque{"description": "d", "imprint": "shop", "family": map[string]any{"build": map[string]any{"bundle": "b"}}}
	got, change := migrateBody(body)
	if len(change) != 0 || !reflect.DeepEqual(got, body) {
		t.Errorf("got %v and %v", got, change)
	}
}

// TestThePluginAnswersMigrate (D-SCH-5, D-PROTO-6): the plugin lists `migrate` for the kind, rewrites the old body
// over the wire, and refuses a message that is no #MigrateInput.
func TestThePluginAnswersMigrate(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	described, err := plugin.Describe(t.Context(), &pb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	var d spec.DescribeOutput
	if err := json.Unmarshal(described.GetDescribe(), &d); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.Method.Kind["marketplace"], "migrate") {
		t.Errorf("the plugin describes the kind with %v, not migrate", d.Method.Kind["marketplace"])
	}
	in, _ := json.Marshal(spec.MigrateInput{Identity: "shop", Body: spec.Opaque{"name": "shop", "families": map[string]any{}}, Referrer: []spec.KindNode{}})
	out, err := plugin.Migrate(t.Context(), &pb.MigrateInput{Migrate: in})
	if err != nil {
		t.Fatal(err)
	}
	var migrated spec.MigrateOutput
	if err := json.Unmarshal(out.GetMigrate(), &migrated); err != nil {
		t.Fatal(err)
	}
	if migrated.Body["imprint"] != "shop" || migrated.Body["family"] == nil || len(migrated.Change) == 0 {
		t.Errorf("the migration answered %+v", migrated)
	}
	bad, _ := json.Marshal(map[string]any{"identity": "shop", "body": map[string]any{}, "referrer": []any{}, "nonsense": true})
	if _, err := plugin.Migrate(t.Context(), &pb.MigrateInput{Migrate: bad}); status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "nonsense: field not allowed") {
		t.Errorf("a message that is no #MigrateInput: %v", err)
	}
}
