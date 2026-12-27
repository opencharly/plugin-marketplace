package marketplace

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// oldMarket is a marketplace node in an earlier form of the kind: `name`, `families`, `keywords`, `profiles`, a list of
// `mcp_servers` and a `server` map.
const oldMarket = `{
	"name": "example-shop",
	"version": "3.1.0",
	"description": "d",
	"caption": "Shop",
	"keeper": "k",
	"codebase": "o/shop",
	"license": "MIT",
	"settings": {
		"source_path": "./plugins"
	},
	"families": {
		"build": {
			"version": "1.2.3",
			"keywords": [
				"a"
			],
			"profiles": [
				"user"
			],
			"mcp_servers": [
				{
					"name": "one",
					"type": "stdio",
					"command": "charly",
					"args": [
						"mcp",
						"serve"
					]
				},
				{
					"name": "two",
					"type": "http",
					"url": "https://example.org/mcp"
				}
			],
			"server": {
				"three": {
					"argv": {
						"argv": [
							"tool",
							"serve"
						]
					}
				},
				"four": {
					"url": {
						"url": "https://example.org/x"
					}
				},
				"five": {}
			}
		},
		"other": {
			"mcp_servers": {
				"six": {
					"type": "http",
					"url": "https://example.org/six"
				},
				"seven": {
					"type": "stdio",
					"command": "tool",
					"args": [
						"s"
					]
				}
			}
		}
	}
}`

// TestTheMigrationRewritesTheFieldsOfAnEarlierForm (D-SCH-5): the fields of an earlier form of the kind are rewritten
// to those #Marketplace declares, each rewrite is named in `change`, and a second run changes nothing.
func TestTheMigrationRewritesTheFieldsOfAnEarlierForm(t *testing.T) {
	var body spec.Opaque
	if err := json.Unmarshal([]byte(oldMarket), &body); err != nil {
		t.Fatal(err)
	}
	got, change := migrateBody(body)
	if got["imprint"] != "example-shop" || got["name"] != nil || got["version"] != nil || got["families"] != nil || got["family"] == nil {
		t.Fatalf("the node is %v", got)
	}
	family, _ := got["family"].(map[string]any)
	build, _ := family["build"].(map[string]any)
	if _, ok := build["version"]; ok {
		t.Errorf("the family keeps its version: %v", build)
	}
	if build["bundle"] != "charly-build" {
		t.Errorf("the family's bundle is %v, want charly-build", build["bundle"])
	}
	if _, ok := got["settings"]; ok {
		t.Errorf("the settings stay: %v", got["settings"])
	}
	if build["keyword"] == nil || build["keywords"] != nil || build["profile"] == nil || build["profiles"] != nil {
		t.Errorf("the family is %v, want the fields keyword and profile", build)
	}
	for _, old := range []string{"mcp_servers", "server"} {
		if _, ok := build[old]; ok {
			t.Errorf("the family keeps %s", old)
		}
	}
	servers, _ := build["mcp_server"].(map[string]any)
	if _, ok := servers["five"]; ok {
		t.Errorf("an empty `server` entry became %v", servers["five"])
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
	for _, want := range []string{"name -> imprint", "version removed", "families -> family", "settings.source_path removed", "family.build: version removed", "family.build: bundle = charly-build", "family.build: keywords -> keyword", "family.build: mcp_servers -> mcp_server", "family.build: server -> mcp_server", "family.other: mcp_servers -> mcp_server"} {
		if !slices.ContainsFunc(change, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("the change names no %q: %v", want, change)
		}
	}
	other, _ := family["other"].(map[string]any)
	if other["bundle"] != "charly-other" || other["mcp_servers"] != nil {
		t.Errorf("the other family is %v", other)
	}
	otherServers, _ := other["mcp_server"].(map[string]any)
	for name, want := range map[string]string{"six": `{"url":"https://example.org/six"}`, "seven": `{"arg":["s"],"command":"tool"}`} {
		raw, _ := json.Marshal(otherServers[name])
		if string(raw) != want {
			t.Errorf("the map-form server %s is %s, want %s", name, raw, want)
		}
	}
	again, none := migrateBody(got)
	if len(none) != 0 || !reflect.DeepEqual(again, got) {
		t.Errorf("the second run changed %v: %v", none, again)
	}
}

// TestAMigratedNodeHoldsToTheSchema (D-SCH-5): a node of either earlier form holds to the kind's schema with the
// fields a person adds.
func TestAMigratedNodeHoldsToTheSchema(t *testing.T) {
	validator, err := sdk.NewSchemaValidator(schema, "schema")
	if err != nil {
		t.Fatal(err)
	}
	for old, want := range map[string]string{
		`{"name": "shop", "version": "1.0.0", "description": "d",
			"settings": {"enabled_plugins": ["charly-build@shop"], "source_path": "./plugins", "hooks": ["h"]},
			"families": {"build": {"category": "commands", "version": "1.0.0", "keywords": ["a"], "profiles": ["user"]}, "plain": {}}}`: `{"imprint": "shop", "description": "d", "settings": {"enabled_family": ["build"]}, "family": {
				"build": {"bundle": "charly-build", "category": "commands", "keyword": ["a"], "profile": ["user"]},
				"plain": {"bundle": "charly-plain", "category": "images"}}}`,
		`{"description": "d", "settings": {"enabled_plugin": ["build"]}, "family": {"build": {
			"mcp_server": {"one": {"url": "https://example.org/one"}}, "server": {"two": {"argv": ["tool", "serve"]}}}}}`: `{"description": "d", "settings": {"enabled_family": ["build"]}, "family": {"build": {"bundle": "charly-build",
				"mcp_server": {"one": {"url": "https://example.org/one"}, "two": {"command": "tool", "arg": ["serve"]}}}}}`,
	} {
		var body, wanted spec.Opaque
		if err := errors.Join(json.Unmarshal([]byte(old), &body), json.Unmarshal([]byte(want), &wanted)); err != nil {
			t.Fatal(err)
		}
		got, change := migrateBody(body)
		if !reflect.DeepEqual(got, wanted) {
			t.Errorf("the node is\n%v, want\n%v\nand the change %v", got, wanted, change)
		}
		if again, none := migrateBody(got); len(none) != 0 || !reflect.DeepEqual(again, got) {
			t.Errorf("the second run changed %v: %v", none, again)
		}
		maps.Copy(got, spec.Opaque{"imprint": "shop", "caption": "Shop", "keeper": "k", "codebase": "o/shop", "license": "MIT"})
		if err := validator.Validate("#Marketplace", got); err != nil {
			t.Errorf("the migrated node does not hold: %v", err)
		}
	}
}

// TestTheMigrationLeavesABodyOfTheSchemaAlone: a body of the fields #Marketplace declares comes back as it is, with no
// change.
func TestTheMigrationLeavesABodyOfTheSchemaAlone(t *testing.T) {
	body := spec.Opaque{"description": "d", "imprint": "shop", "family": map[string]any{"build": map[string]any{"bundle": "b"}}}
	got, change := migrateBody(body)
	if len(change) != 0 || !reflect.DeepEqual(got, body) {
		t.Errorf("got %v and %v", got, change)
	}
}

// TestThePluginAnswersMigrate (D-SCH-5, D-PROTO-6): the plugin lists `migrate` for the kind, rewrites a body of an
// earlier form over the wire, and refuses a message that is no #MigrateInput.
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

// TestTheMigrationLeavesTheRootKeywordsAlone (C3): `keyword` and `profile` live in a family only; a root `keywords`
// is not a field of #Marketplace in any form, so the migration writes one nowhere.
func TestTheMigrationLeavesTheRootKeywordsAlone(t *testing.T) {
	got, change := migrateBody(spec.Opaque{"keywords": []any{"k"}, "profiles": []any{"user"}})
	if _, ok := got["keyword"]; ok || len(change) != 0 {
		t.Errorf("the migration wrote %v with %v, want the root fields untouched", got, change)
	}
}

// TestTheMigrationNamesAMergeOnce (C3): a body that has both `name` and `imprint` gets one line for the two, the merge.
func TestTheMigrationNamesAMergeOnce(t *testing.T) {
	_, change := migrateBody(spec.Opaque{"name": "new", "imprint": "kept"})
	if !slices.Contains(change, "name merged into imprint") || slices.Contains(change, "name -> imprint") {
		t.Errorf("the change is %v, want the merge named once", change)
	}
}

// TestTheMigrationMergesFamiliesAndKeepsWhatIsThere (D-SCH-5): `families` merges into the `family` of the same
// body, a name in both keeps the `family` one, a row of `mcp_server` stays before one of `mcp_servers` or `server`, and
// settings of nothing but `source_path` are taken out whole.
func TestTheMigrationMergesFamiliesAndKeepsWhatIsThere(t *testing.T) {
	body := spec.Opaque{
		"families": map[string]any{"a": map[string]any{"profiles": []any{"user"}}, "b": map[string]any{}},
		"family":   map[string]any{"a": map[string]any{"bundle": "kept"}},
		"settings": map[string]any{"source_path": "./plugins"},
	}
	got, change := migrateBody(body)
	family, _ := got["family"].(map[string]any)
	a, _ := family["a"].(map[string]any)
	b, _ := family["b"].(map[string]any)
	if a["bundle"] != "kept" || a["profile"] != nil || b["bundle"] != "charly-b" {
		t.Errorf("the families are %v", family)
	}
	if _, ok := got["settings"]; ok {
		t.Errorf("empty settings stay: %v", got["settings"])
	}
	if !slices.Contains(change, "families merged into family") || !slices.Contains(change, "settings.source_path removed") {
		t.Errorf("the change is %v", change)
	}

	servers := spec.Opaque{"family": map[string]any{"a": map[string]any{
		"mcp_server":  map[string]any{"one": map[string]any{"url": "https://new"}},
		"mcp_servers": map[string]any{"one": map[string]any{"url": "https://old"}, "two": map[string]any{"command": "c"}},
		"server": map[string]any{
			"one":   map[string]any{"argv": map[string]any{"argv": []any{"old"}}},
			"three": map[string]any{"argv": map[string]any{"argv": []any{"t"}}},
			"four":  map[string]any{"argv": []any{"p", "q"}},
			"five":  map[string]any{"url": "https://plain"},
		},
	}}}
	migrated, _ := migrateBody(servers)
	fam, _ := migrated["family"].(map[string]any)
	a, _ = fam["a"].(map[string]any)
	rows, _ := a["mcp_server"].(map[string]any)
	for name, want := range map[string]string{
		"one":   `{"url":"https://new"}`,
		"two":   `{"command":"c"}`,
		"three": `{"command":"t"}`,
		"four":  `{"arg":["q"],"command":"p"}`,
		"five":  `{"url":"https://plain"}`,
	} {
		raw, _ := json.Marshal(rows[name])
		if string(raw) != want {
			t.Errorf("the server %s is %s, want %s", name, raw, want)
		}
	}
}

// TestTheMigrationLeavesMalformedFieldsAlone (C8): a value of an earlier field that is no list or map is no rewrite
// target and stays as it is, and a non-string entry of a plugin list names no family.
func TestTheMigrationLeavesMalformedFieldsAlone(t *testing.T) {
	got, _ := migrateBody(spec.Opaque{
		"settings": map[string]any{"enabled_plugins": "not-a-list"},
		"family":   map[string]any{"a": map[string]any{"mcp_server": "not-a-map", "server": "not-a-map"}},
	})
	if settings, _ := got["settings"].(map[string]any); settings["enabled_plugins"] != "not-a-list" {
		t.Errorf("the settings are %v, want the non-list kept", got["settings"])
	}
	family, _ := got["family"].(map[string]any)
	a, _ := family["a"].(map[string]any)
	if a["mcp_server"] != "not-a-map" || a["server"] != "not-a-map" {
		t.Errorf("the family is %v, want the non-map values kept", a)
	}
	if names := toStringsAny(enabledFamilies([]any{"charly-build@shop", 5})); !slices.Equal(names, []string{"build", ""}) {
		t.Errorf("the plugin list names %v, want build and the entry that is no string as empty", names)
	}
}
