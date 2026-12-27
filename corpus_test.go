package marketplace

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/spec"
)

// load is a load a corpus is written from: its nodes, and the text of each file by its digest.
type load struct {
	nodes spec.NodeSet
	text  map[spec.Digest]string
}

func (l load) content(digest spec.Digest) (string, error) {
	text, ok := l.text[digest]
	if !ok {
		return "", fmt.Errorf("the store has no %s", digest)
	}
	return text, nil
}

// add puts a node with its files into the load.
func (l load) add(t *testing.T, name, kind, body string, files map[string]string) {
	t.Helper()
	node := spec.LoadNode{Kind: spec.Word(kind), File: map[string]spec.Digest{}}
	if err := json.Unmarshal([]byte(body), &node.Body); err != nil {
		t.Fatal(err)
	}
	for at, text := range files {
		digest := spec.Digest(name + " " + at)
		node.File[at], l.text[digest] = digest, text
	}
	l.nodes[name] = node
}

func (l load) skill(t *testing.T, name, family, moniker, text string) {
	t.Helper()
	at := "s/" + moniker + "/SKILL.md"
	l.add(t, name, "skill", fmt.Sprintf(`{"description": "d", "family": %q, "location": %q, "trigger": ["a | b"]}`, family, at),
		map[string]string{at: "---\nname: " + moniker + "\n---\n\n" + text + "\n"})
}

const market = `{
	"description": "d", "caption": "Shop", "imprint": "shop", "keeper": "k", "codebase": "o/shop", "license": "MIT",
	"settings": {"enabled_family": ["build"]},
	"family": {
		"build": {"bundle": "shop-build", "category": "development", "profile": ["user"],
			"mcp_server": {"one": {"command": "charly", "arg": ["mcp", "serve"], "env": {"A": "b"}}, "two": {"url": "https://example.org/mcp"}}},
		"core": {"bundle": "shop-core", "category": "development"}
	}
}`

// newLoad is a shop with one skill of its own and one of a project it imports.
func newLoad(t *testing.T) load {
	t.Helper()
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	l.add(t, "shop", "marketplace", market, nil)
	l.skill(t, "own-skill", "core", "own", "Own.")
	l.skill(t, "box.new-skill", "build", "new", "New.")
	return l
}

func TestACorpusHasTheSkillsOfTheProjectAndOfItsImports(t *testing.T) {
	l := newLoad(t)
	l.skill(t, "mid.box.new-skill", "build", "new", "An earlier text.")
	l.skill(t, "mid.box.old-skill", "gone", "old", "Of a family this marketplace does not have.")
	l.add(t, "mid.shop", "marketplace", market, nil)
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		".agents/plugins/marketplace.json", ".claude-plugin/marketplace.json", ".well-known/skills/index.json", "DISPATCHER.md",
		"build/.claude-plugin/plugin.json", "build/.codex-plugin/plugin.json", "build/.mcp.json", "build/skills/new/SKILL.md",
		"core/.claude-plugin/plugin.json", "core/.codex-plugin/plugin.json", "core/skills/own/SKILL.md",
		"package.json", "profiles.json",
	}
	if got := slices.Sorted(maps.Keys(files)); !slices.Equal(got, want) {
		t.Errorf("the corpus has %q, want %q", got, want)
	}
	if got, want := files["build/skills/new/SKILL.md"], "---\nname: new\n---\n\n"+banner+"\n\nNew.\n"; got != want {
		t.Errorf("the page is %q, want %q", got, want)
	}
	if got, want := files["DISPATCHER.md"], "| a   b | `/shop-build:new` |"; !strings.Contains(got, want) {
		t.Errorf("the dispatcher has no %q: %s", want, got)
	}
}

func TestTheManifestsSayWhatTheMarketplaceSays(t *testing.T) {
	l := newLoad(t)
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ file, want string }{
		{"build/.mcp.json", `"args": [ "mcp", "serve" ], "command": "charly"`},
		{"build/.mcp.json", `"env": { "A": "b" }`},
		{"build/.mcp.json", `"type": "http", "url": "https://example.org/mcp"`},
		{"build/.claude-plugin/plugin.json", `"mcpServers": "./.mcp.json", "name": "shop-build", "repository": "https://github.com/o/shop"`},
		{".claude-plugin/marketplace.json", `"name": "shop", "owner": { "name": "k" }`},
		{".agents/plugins/marketplace.json", `"name": "shop-build", "policy": { "authentication": "ON_INSTALL", "installation": "INSTALLED_BY_DEFAULT" }`},
		{".agents/plugins/marketplace.json", `"name": "shop-core", "policy": { "authentication": "ON_INSTALL", "installation": "AVAILABLE" }`},
		{"profiles.json", `"container": [], "developer": [], "user": [ "shop-build" ]`},
		{".well-known/skills/index.json", `{ "files": [ "SKILL.md" ], "name": "new" }`},
	} {
		if got := strings.Join(strings.Fields(files[test.file]), " "); !strings.Contains(got, test.want) {
			t.Errorf("%s has no %s: %s", test.file, test.want, got)
		}
	}
}

func TestAPageBringsItsReferencesAndAnAgentItsModel(t *testing.T) {
	l := newLoad(t)
	l.add(t, "ref-skill", "skill", `{"description": "d", "family": "core", "location": "s/ref/SKILL.md"}`, map[string]string{
		"s/ref/SKILL.md": "---\nname: ref\n---\nText.\n", "s/ref/references/more.md": "More.\n",
	})
	l.add(t, "judge", "skill", `{"description": "d", "family": "core", "location": "a/judge.md", "agent": {"tool": ["Bash", "Read"]}}`,
		map[string]string{"a/judge.md": "---\nname: judge\n---\nJudge.\n"})
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := files["core/skills/ref/references/more.md"], banner+"\n\nMore.\n"; got != want {
		t.Errorf("the reference is %q, want %q", got, want)
	}
	if got, want := files["core/agents/judge.md"], "---\nname: judge\nmodel: inherit\ntools: Bash, Read\n---\n\n"+banner+"\n\nJudge.\n"; got != want {
		t.Errorf("the agent definition is %q, want %q", got, want)
	}
	if index := files[".well-known/skills/index.json"]; !strings.Contains(index, `"name": "ref"`) || strings.Contains(index, `"judge"`) {
		t.Errorf("the index is %s, want the skill ref and no agent definition", index)
	}
}

func TestACorpusThatCannotBeWrittenIsAnError(t *testing.T) {
	agent := `{"description": "d", "family": "core", "location": "a/judge.md", "agent": {}}`
	for name, test := range map[string]struct {
		change func(load)
		want   string
	}{
		"two pages of one name": {func(l load) { l.skill(t, "mid.other", "build", "new", "x") },
			"box.new-skill and mid.other are both build/skills/new/SKILL.md"},
		"a family nobody declares": {func(l load) { l.skill(t, "x", "gone", "x", "x") }, "x: the marketplace has no family gone"},
		"a family without a page":  {func(l load) { delete(l.nodes, "own-skill") }, "the family core has no skill"},
		"no marketplace":           {func(l load) { delete(l.nodes, "shop") }, "this one has 0"},
		"two marketplaces":         {func(l load) { l.add(t, "store", "marketplace", market, nil) }, "this one has 2: shop, store"},
		"a reference in a directory": {func(l load) {
			l.add(t, "bad", "skill", `{"description": "d", "family": "core", "location": "s/bad/SKILL.md"}`, map[string]string{
				"s/bad/SKILL.md": "---\nname: bad\n---\nX.\n", "s/bad/references/sub/x.md": "X.\n"})
		}, "s/bad/references/sub/x.md is no <stem>.md file"},
		"a reference that is no Markdown": {func(l load) {
			l.add(t, "bad", "skill", `{"description": "d", "family": "core", "location": "s/bad/SKILL.md"}`, map[string]string{
				"s/bad/SKILL.md": "---\nname: bad\n---\nX.\n", "s/bad/references/x.txt": "X.\n"})
		}, "s/bad/references/x.txt is no <stem>.md file"},
		"a file core does not give": {func(l load) { delete(l.text, "own-skill s/own/SKILL.md") }, "the store has no"},
		"a node without its file": {func(l load) { l.add(t, "judge", "skill", agent, nil) },
			"judge: core gave no text for a/judge.md"},
		"no frontmatter": {func(l load) { l.add(t, "judge", "skill", agent, map[string]string{"a/judge.md": "Judge."}) },
			"a/judge.md has no frontmatter"},
		"a model in the file": {func(l load) {
			l.add(t, "judge", "skill", agent, map[string]string{"a/judge.md": "---\nmodel: x\n---\nJudge."})
		}, `has "model:", which its node gives`},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLoad(t)
			test.change(l)
			if _, err := newCorpus(l.nodes, l.content); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("the error is %v, want one with %q", err, test.want)
			}
		})
	}
}

func TestARunWritesWhatDiffersAndRemovesWhatIsGone(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	run := func(written, removed int) {
		t.Helper()
		files, err := newCorpus(l.nodes, l.content)
		if err != nil {
			t.Fatal(err)
		}
		done, err := write(dir, files)
		if err != nil || len(done.Written) != written || len(done.Removed) != removed || int(done.Files) != len(files) {
			t.Errorf("the run answers %+v and %v, want %d files, %d written and %d removed", done, err, len(files), written, removed)
		}
	}
	run(13, 0)
	run(0, 0)
	l.skill(t, "more-skill", "core", "more", "More.")
	run(3, 0) // the page, the index and the dispatcher
	delete(l.nodes, "more-skill")
	run(2, 1)
	if _, err := os.Stat(filepath.Join(dir, "core/skills/more")); !os.IsNotExist(err) {
		t.Errorf("the directory of the removed page: %v", err)
	}
}

func TestAFileOfAPersonIsNeverTouched(t *testing.T) {
	dir := t.TempDir()
	at := filepath.Join(dir, "core/skills/own/SKILL.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := newLoad(t)
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write(dir, files); err == nil || !strings.Contains(err.Error(), "core/skills/own/SKILL.md is there and is not generated") {
		t.Errorf("the error is %v", err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
		t.Errorf("a refused run left %v and %v", left, err)
	}
	if raw, err := os.ReadFile(at); err != nil || string(raw) != "mine" {
		t.Errorf("the file is %q and %v", raw, err)
	}
}

func TestTwoFamiliesNeverShareABundle(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	for bundle, want := range map[string]string{
		"shop-core":  "",
		"shop-build": `the families build, core all install as the bundle "shop-build" (D-VAL-28)`,
	} {
		node := spec.ValidateInput{Identity: "shop"}
		body := strings.Replace(market, `"bundle": "shop-core"`, fmt.Sprintf(`"bundle": %q`, bundle), 1)
		if err := json.Unmarshal([]byte(body), &node.Body); err != nil {
			t.Fatal(err)
		}
		broken, failure := plugintest.Validate(t.Context(), t, plugin, "marketplace", node)
		var got string
		for _, one := range broken {
			got += one.Message
		}
		if failure != "" || got != want {
			t.Errorf("with the bundle %s: %q and %q, want %q", bundle, got, failure, want)
		}
	}
}

// TestAPluginOfAPersonStays (C1): the families are those the catalog of an earlier run names, so a plugin of a person
// is neither rewritten nor removed.
func TestAPluginOfAPersonStays(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	own := filepath.Join(dir, "mytool/.claude-plugin/plugin.json")
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if done, err := write(dir, files); err != nil || len(done.Removed) != 0 {
		t.Errorf("the run answers %+v and %v", done, err)
	}
	if raw, err := os.ReadFile(own); err != nil || string(raw) != "mine" {
		t.Errorf("the file is %q and %v", raw, err)
	}
}

// TestAMalformedCatalogIsOverwritten (C1): the catalog at the root is the command's own; one that is no JSON names no
// family and the run overwrites it.
func TestAMalformedCatalogIsOverwritten(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	at := filepath.Join(dir, ".claude-plugin/marketplace.json")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	done, err := write(dir, files)
	if err != nil || len(done.Removed) != 0 || !slices.Contains(done.Written, ".claude-plugin/marketplace.json") {
		t.Errorf("the run answers %+v and %v", done, err)
	}
	if raw, err := os.ReadFile(at); err != nil || string(raw) == "not json" {
		t.Errorf("the catalog is %q and %v, want it rewritten", raw, err)
	}
}

// TestAFamilyManifestOfAPersonIsRefused (C1): a hand-written manifest standing where a family's belongs, that no
// earlier run wrote, is refused before anything changes.
func TestAFamilyManifestOfAPersonIsRefused(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	at := filepath.Join(dir, "core/.claude-plugin/plugin.json")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(`{"name":"mine"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write(dir, files); err == nil || !strings.Contains(err.Error(), "core/.claude-plugin/plugin.json is there and is not generated") {
		t.Errorf("the run: %v, want the hand-written manifest refused", err)
	}
	if raw, err := os.ReadFile(at); err != nil || string(raw) != `{"name":"mine"}` {
		t.Errorf("the manifest is %q and %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "core/skills/own/SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("a page was written beside the refusal: %v", err)
	}
}

// TestAHostQualifiedCodebaseIsItsOwnAddress (D-REF-3): a repository on another host is its own https address, not
// github.com's.
func TestAHostQualifiedCodebaseIsItsOwnAddress(t *testing.T) {
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	l.add(t, "shop", "marketplace", strings.Replace(market, `"o/shop"`, `"gitlab.example/o/shop"`, 1), nil)
	l.skill(t, "own-skill", "core", "own", "Own.")
	l.skill(t, "box.new-skill", "build", "new", "New.")
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{".claude-plugin/marketplace.json", "build/.claude-plugin/plugin.json"} {
		if !strings.Contains(files[at], `"repository": "https://gitlab.example/o/shop"`) {
			t.Errorf("%s has no address of the host: %s", at, files[at])
		}
	}
}

// TestAFamilyWithoutCaptionOrDescriptionFallsBackToItsBundle (D-VAL-28, D-KIND-6): Codex's manifest shows the
// family's caption and description, or its bundle when the family gives none.
func TestAFamilyWithoutCaptionOrDescriptionFallsBackToItsBundle(t *testing.T) {
	files, err := newCorpus(newLoad(t).nodes, newLoad(t).content)
	if err != nil {
		t.Fatal(err)
	}
	for at, wants := range map[string][]string{
		"build/.codex-plugin/plugin.json": {
			`"displayName": "shop-build"`, `"shortDescription": "shop-build"`, `"longDescription": "shop-build"`,
			`"defaultPrompt": [ "Use shop-build for this task." ]`,
		},
		"core/.codex-plugin/plugin.json": {`"displayName": "shop-core"`},
	} {
		codex := strings.Join(strings.Fields(files[at]), " ")
		for _, want := range wants {
			if !strings.Contains(codex, want) {
				t.Errorf("%s has no %s: %s", at, want, files[at])
			}
		}
	}
}

// TestAnAgentKeepsTheModelItsNodeGives (D-KIND-6): the frontmatter carries the model the node names, and `inherit`
// when it names none.
func TestAnAgentKeepsTheModelItsNodeGives(t *testing.T) {
	l := newLoad(t)
	l.add(t, "judge", "skill", `{"description": "d", "family": "core", "location": "a/judge.md", "agent": {"model": "opus", "tool": ["Bash"]}}`,
		map[string]string{"a/judge.md": "---\nname: judge\n---\nJudge.\n"})
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if got := files["core/agents/judge.md"]; !strings.Contains(got, "model: opus\ntools: Bash\n") {
		t.Errorf("the agent definition is %q, want the model its node names", got)
	}
}

// TestAServerWithNoArgOrEnvIsJustItsCommand (D-LAW-1): an empty arg or env is not written into `.mcp.json`.
func TestAServerWithNoArgOrEnvIsJustItsCommand(t *testing.T) {
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	l.add(t, "shop", "marketplace", strings.Replace(market,
		`"mcp_server": {"one": {"command": "charly", "arg": ["mcp", "serve"], "env": {"A": "b"}}, "two": {"url": "https://example.org/mcp"}}`,
		`"mcp_server": {"plain": {"command": "plain", "arg": [], "env": {}}}`, 1), nil)
	l.skill(t, "own-skill", "core", "own", "Own.")
	l.skill(t, "box.new-skill", "build", "new", "New.")
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(strings.Fields(files["build/.mcp.json"]), " "), `{ "mcpServers": { "plain": { "command": "plain" } } }`; got != want {
		t.Errorf("the .mcp.json is %s, want %s", got, want)
	}
}

// TestASkillWithoutTriggerIsNotInTheDispatcher (D-KIND-6): a skill that names no trigger has no row in DISPATCHER.md.
func TestASkillWithoutTriggerIsNotInTheDispatcher(t *testing.T) {
	l := newLoad(t)
	l.add(t, "quiet-skill", "skill", `{"description": "d", "family": "core", "location": "s/quiet/SKILL.md"}`,
		map[string]string{"s/quiet/SKILL.md": "---\nname: quiet\n---\nQuiet.\n"})
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(files["DISPATCHER.md"], "shop-core:quiet") {
		t.Errorf("the dispatcher names a skill without a trigger: %s", files["DISPATCHER.md"])
	}
}

// TestAnAgentFileWithToolsIsRefused (D-KIND-6): the frontmatter of an agent definition names neither `model:` nor
// `tools:`; the node gives both.
func TestAnAgentFileWithToolsIsRefused(t *testing.T) {
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	l.add(t, "shop", "marketplace", market, nil)
	l.skill(t, "own-skill", "core", "own", "Own.")
	l.skill(t, "box.new-skill", "build", "new", "New.")
	l.add(t, "judge", "skill", `{"description": "d", "family": "core", "location": "a/judge.md", "agent": {}}`,
		map[string]string{"a/judge.md": "---\nname: judge\ntools: Bash\n---\nJudge.\n"})
	if _, err := newCorpus(l.nodes, l.content); err == nil || !strings.Contains(err.Error(), `frontmatter of a/judge.md has "tools:"`) {
		t.Errorf("got %v, want the tools: frontmatter refused", err)
	}
}

// TestTheManifestsShowTheMarketplaceAsTheNodeSays (D-KIND-6): the homepage, a family's description and its keywords
// reach the manifests; a marketplace with no settings installs every family by default; the skill index is sorted by
// moniker whatever order the families come in.
func TestTheManifestsShowTheMarketplaceAsTheNodeSays(t *testing.T) {
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	plain := strings.Replace(market, `"license": "MIT",`, `"license": "MIT", "homepage": "https://example.org/shop",`, 1)
	plain = strings.Replace(plain, `"settings": {"enabled_family": ["build"]},`, "", 1)
	plain = strings.Replace(plain, `"category": "development", "profile": ["user"],`,
		`"category": "development", "profile": ["user"], "description": "Building boxes.", "keyword": ["a", "b"],`, 1)
	l.add(t, "shop", "marketplace", plain, nil)
	l.skill(t, "own-skill", "core", "aaa", "Own.")
	l.skill(t, "box.new-skill", "build", "zzz", "New.")
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	for at, wants := range map[string][]string{
		".claude-plugin/marketplace.json":  {`"homepage": "https://example.org/shop"`},
		"build/.claude-plugin/plugin.json": {`"description": "Building boxes."`, `"keywords": [ "a", "b" ]`},
		".agents/plugins/marketplace.json": {`"name": "shop-build"`, `"installation": "INSTALLED_BY_DEFAULT"`, `"name": "shop-core"`},
		".well-known/skills/index.json":    {`"name": "aaa"`},
	} {
		text := strings.Join(strings.Fields(files[at]), " ")
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s has no %s: %s", at, want, files[at])
			}
		}
	}
	if got := files[".agents/plugins/marketplace.json"]; strings.Contains(got, "AVAILABLE") {
		t.Errorf("a marketplace without settings leaves a family out: %s", got)
	}
	index := files[".well-known/skills/index.json"]
	if a, z := strings.Index(index, `"name": "aaa"`), strings.Index(index, `"name": "zzz"`); a < 0 || z < 0 || a > z {
		t.Errorf("the index is not sorted by moniker: %s", index)
	}
}

// TestAnAgentReferenceAndANotesFileStayUnwritten (D-KIND-6): a file in an agent definition's `references/` is neither
// written nor refused, and a file of a person in a family's tree that is no Markdown file stays where it is.
func TestAnAgentReferenceAndANotesFileStayUnwritten(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	l.add(t, "judge", "skill", `{"description": "d", "family": "core", "location": "a/judge.md", "agent": {}}`, map[string]string{
		"a/judge.md": "---\nname: judge\n---\nJudge.\n", "a/references/notes.md": "Notes.\n",
	})
	notes := filepath.Join(dir, "build/skills/new/notes.txt")
	if err := os.MkdirAll(filepath.Dir(notes), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	for at := range files {
		if strings.Contains(at, "a/references") || strings.Contains(at, "judge/references") {
			t.Errorf("the agent's reference became %s", at)
		}
	}
	done, err := write(dir, files)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(done.Removed, "build/skills/new/notes.txt") || slices.Contains(done.Written, "build/skills/new/notes.txt") {
		t.Errorf("the run touched notes.txt: %+v", done)
	}
	if raw, err := os.ReadFile(notes); err != nil || string(raw) != "mine" {
		t.Errorf("notes.txt is %q and %v", raw, err)
	}
}

// TestACatalogEntryWithoutASourceNamesNoFamily (C1): a root catalog listing a plugin without a source leaves the
// project's directories alone.
func TestACatalogEntryWithoutASourceNamesNoFamily(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	at := filepath.Join(dir, ".claude-plugin/marketplace.json")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(`{"plugins": [{"source": ""}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(dir, "mytool/.claude-plugin/plugin.json")
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if done, err := write(dir, files); err != nil || len(done.Removed) != 0 {
		t.Errorf("the run answers %+v and %v", done, err)
	}
	if raw, err := os.ReadFile(own); err != nil || string(raw) != "mine" {
		t.Errorf("mytool is %q and %v", raw, err)
	}
}

// TestTheMigrationMergesAKeywordAndProfileAlreadyThere (D-SCH-5): a family that carries both `keyword` and `keywords`
// keeps its `keyword`, and the merge is named once; a family that is no map is left as it is.
func TestTheMigrationMergesAKeywordAndProfileAlreadyThere(t *testing.T) {
	got, change := migrateBody(spec.Opaque{"family": map[string]any{
		"a": map[string]any{"keyword": []any{"new"}, "keywords": []any{"old"}, "profile": []any{"user"}, "profiles": []any{"container"}},
		"b": "not a map",
	}})
	family, _ := got["family"].(map[string]any)
	a, _ := family["a"].(map[string]any)
	if !slices.Equal(toStringsAny(a["keyword"]), []string{"new"}) || !slices.Equal(toStringsAny(a["profile"]), []string{"user"}) {
		t.Errorf("the family's keyword and profile are %v and %v", a["keyword"], a["profile"])
	}
	if family["b"] != "not a map" {
		t.Errorf("the non-map family became %v", family["b"])
	}
	for _, want := range []string{"family.a: keywords merged into keyword", "family.a: profiles merged into profile"} {
		if !slices.Contains(change, want) {
			t.Errorf("the change %v has no %q", change, want)
		}
	}
}

// toStringsAny is a JSON list of words as []string, nil when it is none.
func toStringsAny(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, item := range list {
		word, _ := item.(string)
		out = append(out, word)
	}
	return out
}
