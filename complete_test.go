package marketplace

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/spec"
)

// fullMarket uses every field of the kind but `settings`, so a harness enables every family.
const fullMarket = `{
	"description": "Things.", "caption": "Shop", "imprint": "shop", "keeper": "k", "codebase": "o/shop", "license": "MIT",
	"homepage": "https://example.org",
	"family": {
		"alpha": {"bundle": "shop-alpha", "caption": "Alpha", "description": "First.", "category": "commands",
			"keyword": ["a", "b"], "profile": ["user", "developer"],
			"mcp_server": {"one": {"command": "tool", "arg": ["serve"], "env": {"A": "b"}}, "three": {"command": "tool"}, "two": {"url": "https://example.org/mcp"}}},
		"beta": {"bundle": "shop-beta", "category": "development"}
	}
}`

// The whole corpus of a marketplace, each file as a harness reads it. The names of the skills are in another order
// than their nodes and their families.
func TestTheWholeCorpus(t *testing.T) {
	l := load{spec.NodeSet{}, map[spec.Digest]string{}}
	l.add(t, "shop", "marketplace", fullMarket, nil)
	l.add(t, "a-skill", "skill", `{"description": "d", "family": "alpha", "location": "s/zed/SKILL.md", "trigger": ["one | two", "three\nfour"]}`, map[string]string{
		"s/zed/SKILL.md": "---\nname: zed\n---\nZed.\n", "s/zed/references/b.md": "B.\n", "s/zed/references/a.md": "A.\n",
		"s/zed/notes.txt": "No page.\n",
	})
	l.add(t, "b-skill", "skill", `{"description": "d", "family": "alpha", "location": "s/mid/SKILL.md", "trigger": ["mid"]}`,
		map[string]string{"s/mid/SKILL.md": "---\nname: mid\n---\nMid.\n"})
	l.add(t, "c-agent", "skill", `{"description": "d", "family": "alpha", "location": "a/aide.md", "agent": {}}`,
		map[string]string{"a/aide.md": "---\nname: aide\n---\nAide.\n", "a/references/more.txt": "No page.\n"})
	l.add(t, "d-skill", "skill", `{"description": "d", "family": "beta", "location": "s/first/SKILL.md", "trigger": ["go"]}`,
		map[string]string{"s/first/SKILL.md": "---\nname: first\n---\nFirst.\n"})
	got, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		".claude-plugin/marketplace.json": `{"name": "shop", "description": "Things.", "owner": {"name": "k"}, "plugins": [
			{"name": "shop-alpha", "description": "First.", "author": {"name": "k"}, "homepage": "https://example.org", "keywords": ["a", "b"], "license": "MIT", "repository": "https://github.com/o/shop", "category": "commands", "source": "./alpha"},
			{"name": "shop-beta", "author": {"name": "k"}, "homepage": "https://example.org", "license": "MIT", "repository": "https://github.com/o/shop", "category": "development", "source": "./beta"}]}`,
		".agents/plugins/marketplace.json": `{"name": "shop", "interface": {"displayName": "Shop"}, "plugins": [
			{"name": "shop-alpha", "category": "commands", "source": {"source": "local", "path": "./alpha"}, "policy": {"installation": "INSTALLED_BY_DEFAULT", "authentication": "ON_INSTALL"}},
			{"name": "shop-beta", "category": "development", "source": {"source": "local", "path": "./beta"}, "policy": {"installation": "INSTALLED_BY_DEFAULT", "authentication": "ON_INSTALL"}}]}`,
		".well-known/skills/index.json": `{"skills": [{"name": "first", "files": ["SKILL.md"]}, {"name": "mid", "files": ["SKILL.md"]},
			{"name": "zed", "files": ["SKILL.md", "references/a.md", "references/b.md"]}]}`,
		"package.json":  `{"name": "shop", "description": "Things.", "license": "MIT", "keywords": ["pi-package"], "pi": {"skills": ["./*/skills"]}}`,
		"profiles.json": `{"developer": ["shop-alpha"], "user": ["shop-alpha"], "container": []}`,
		"DISPATCHER.md": "<!-- BEGIN GENERATED SKILL DISPATCHER -->\n| Trigger (what the user said or you're about to do) | Skill to load |\n|---|---|\n" +
			"| mid | `/shop-alpha:mid` |\n| one   two / three four | `/shop-alpha:zed` |\n| go | `/shop-beta:first` |\n<!-- END GENERATED SKILL DISPATCHER -->\n",
		"alpha/.claude-plugin/plugin.json": `{"name": "shop-alpha", "description": "First.", "author": {"name": "k"}, "homepage": "https://example.org", "keywords": ["a", "b"], "license": "MIT", "repository": "https://github.com/o/shop", "mcpServers": "./.mcp.json"}`,
		"alpha/.codex-plugin/plugin.json": `{"name": "shop-alpha", "description": "First.", "author": {"name": "k"}, "repository": "https://github.com/o/shop", "skills": "./skills/", "mcpServers": "./.mcp.json",
			"interface": {"displayName": "Alpha", "shortDescription": "First.", "longDescription": "First.", "developerName": "k", "category": "commands",
				"capabilities": ["Instructions"], "defaultPrompt": ["Use Alpha for this task."]}}`,
		"alpha/.mcp.json":                 `{"mcpServers": {"one": {"command": "tool", "args": ["serve"], "env": {"A": "b"}}, "three": {"command": "tool"}, "two": {"type": "http", "url": "https://example.org/mcp"}}}`,
		"beta/.claude-plugin/plugin.json": `{"name": "shop-beta", "author": {"name": "k"}, "homepage": "https://example.org", "license": "MIT", "repository": "https://github.com/o/shop"}`,
		"beta/.codex-plugin/plugin.json": `{"name": "shop-beta", "description": "shop-beta", "author": {"name": "k"}, "repository": "https://github.com/o/shop", "skills": "./skills/",
			"interface": {"displayName": "shop-beta", "shortDescription": "shop-beta", "longDescription": "shop-beta", "developerName": "k", "category": "development",
				"capabilities": ["Instructions"], "defaultPrompt": ["Use shop-beta for this task."]}}`,
		"alpha/agents/aide.md":             "---\nname: aide\nmodel: inherit\n---\n\n" + banner + "\n\nAide.\n",
		"alpha/skills/mid/SKILL.md":        "---\nname: mid\n---\n\n" + banner + "\n\nMid.\n",
		"alpha/skills/zed/SKILL.md":        "---\nname: zed\n---\n\n" + banner + "\n\nZed.\n",
		"alpha/skills/zed/references/a.md": banner + "\n\nA.\n",
		"alpha/skills/zed/references/b.md": banner + "\n\nB.\n",
		"beta/skills/first/SKILL.md":       "---\nname: first\n---\n\n" + banner + "\n\nFirst.\n",
	}
	for _, at := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[at]; !ok {
			t.Errorf("the corpus has %s", at)
		}
	}
	for at, text := range want {
		if strings.HasSuffix(at, ".json") {
			var a, b any
			if err := errors.Join(json.Unmarshal([]byte(got[at]), &a), json.Unmarshal([]byte(text), &b)); err != nil {
				t.Errorf("%s: %v", at, err)
			}
			if reflect.DeepEqual(a, b) {
				continue
			}
		}
		if got[at] != text {
			t.Errorf("%s is\n%s\nwant\n%s", at, got[at], text)
		}
	}
}

func TestAPageThatCannotBeReadIsAnError(t *testing.T) {
	for text, want := range map[string]string{
		"name: x\n---\nText.\n": "s/x/SKILL.md has no frontmatter",
		"---\nname: x\nText.\n": "s/x/SKILL.md has no frontmatter",
	} {
		l := newLoad(t)
		l.add(t, "x-skill", "skill", `{"description": "d", "family": "core", "location": "s/x/SKILL.md"}`, map[string]string{"s/x/SKILL.md": text})
		if _, err := newCorpus(l.nodes, l.content); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: the error is %v, want one with %q", text, err, want)
		}
	}
	l := newLoad(t)
	l.add(t, "x-skill", "skill", `{"description": 5}`, nil)
	if _, err := newCorpus(l.nodes, l.content); err == nil || !strings.Contains(err.Error(), "x-skill: json: cannot unmarshal number") {
		t.Errorf("a body of another shape: %v", err)
	}
}

// A run counts the files of the corpus, and leaves what a person put into the directory of a family.
func TestARunLeavesTheFilesOfAPersonInAFamily(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write(dir, files); err != nil {
		t.Fatal(err)
	}
	own := map[string]string{
		"core/skills/own/notes.txt": "<!-- GENERATED by `charly marketplace generate`", "core/skills/mine/SKILL.md": "mine",
	}
	put(t, dir, own)
	done, err := write(dir, files)
	if err != nil || int(done.Files) != len(files) || len(done.Written) != 0 || len(done.Removed) != 0 {
		t.Errorf("the run answers %+v and %v, want %d files and nothing changed", done, err, len(files))
	}
	for at, text := range own {
		if raw, err := os.ReadFile(filepath.Join(dir, at)); err != nil || string(raw) != text {
			t.Errorf("%s is %q and %v", at, raw, err)
		}
	}
}

// put writes files of a person below dir.
func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for at, text := range files {
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(dir, at)), 0o755), os.WriteFile(filepath.Join(dir, at), []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
}

// A plugin of a person stays whatever the catalog at the root names: before the first run, and in the run that removes
// a family beside it. A page that quotes the banner is the person's too.
func TestAPluginOfAPersonStays(t *testing.T) {
	quoted := "---\nname: own\n---\n\nEach page starts with:\n\n" + banner + "\n"
	own := map[string]string{
		"mytool/.claude-plugin/plugin.json": "{}", "mytool/.codex-plugin/plugin.json": "{}", "mytool/.mcp.json": "{}",
		"mytool/skills/own/SKILL.md": quoted, "mytool/agents/own.md": "Mine.\n", ".agents/skills/own/SKILL.md": banner,
	}
	for _, catalog := range []string{
		`{"name": "mine", "owner": {"name": "me"}, "plugins": [{"name": "mytool", "source": "./mytool"}]}`,
		`{"name": "mine", "owner": {"name": "me"}, "plugins": [{"name": "mytool", "source": "./mytool", "category": "development", "license": "MIT",
			"repository": "https://example.org/mytool", "author": {"name": "me"}}]}`,
		`{"plugins": [{"source": ""}, {"source": "."}]}`, `{"plugins": [{"source": 5}]}`, "not json",
	} {
		dir, l := t.TempDir(), newLoad(t)
		put(t, dir, own)
		put(t, dir, map[string]string{".claude-plugin/marketplace.json": catalog})
		files, err := newCorpus(l.nodes, l.content)
		if err != nil {
			t.Fatal(err)
		}
		done, err := write(dir, files)
		if err != nil || len(done.Written) != len(files) || len(done.Removed) != 0 {
			t.Errorf("%s: the first run answers %+v and %v", catalog, done, err)
		}
		put(t, dir, map[string]string{".claude-plugin/marketplace.json": catalog})
		done, err = write(dir, map[string]string{".claude-plugin/marketplace.json": "{}", "empty": ""})
		if want := []spec.RelPath{".claude-plugin/marketplace.json", "empty"}; err != nil || !slices.Equal(done.Written, want) || len(done.Removed) != len(files)-1 {
			t.Errorf("%s: the run without a family answers %+v and %v", catalog, done, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "core")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the family that is gone: %v", catalog, err)
		}
		for at, text := range own {
			if raw, err := os.ReadFile(filepath.Join(dir, at)); err != nil || string(raw) != text {
				t.Errorf("%s: %s is %q and %v", catalog, at, raw, err)
			}
		}
	}
}

// A run that ended while it wrote the pages of a family leaves nothing the next run takes for a person's.
func TestTheRunAfterAnInterruptedOneCompletesIt(t *testing.T) {
	files := map[string]string{
		"core/.claude-plugin/plugin.json": "{}", "core/skills/a/SKILL.md": banner + "\n", "core/skills/b/SKILL.md": banner + "\n",
	}
	for _, ends := range []string{"core/skills/a", "core/skills/b"} {
		dir := t.TempDir()
		// A link to nothing is no file to refuse, and no directory to write to.
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "core/skills"), 0o755), os.Symlink("nothing", filepath.Join(dir, ends))); err != nil {
			t.Fatal(err)
		}
		if done, err := write(dir, files); err == nil {
			t.Errorf("%s: the first run answers %+v", ends, done)
		}
		if err := os.Remove(filepath.Join(dir, ends)); err != nil {
			t.Fatal(err)
		}
		if _, err := write(dir, files); err != nil {
			t.Errorf("%s: the next run: %v", ends, err)
		}
		if done, err := write(dir, files); err != nil || len(done.Written)+len(done.Removed) != 0 {
			t.Errorf("%s: the run after it answers %+v and %v", ends, done, err)
		}
	}
}

// A file that cannot be read ends the run before it changes anything.
func TestAFileThatCannotBeReadEndsTheRun(t *testing.T) {
	if _, err := write(filepath.Join(t.TempDir(), "gone"), nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a project that is not there: %v", err)
	}
	l := newLoad(t)
	files, err := newCorpus(l.nodes, l.content)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []string{"package.json", "core/.mcp.json", "core/skills/own/link.md"} {
		dir := t.TempDir()
		if _, err := write(dir, files); err != nil {
			t.Fatal(err)
		}
		full := filepath.Join(dir, at)
		if err := os.RemoveAll(full); err != nil {
			t.Fatal(err)
		}
		// Neither a directory nor a link out of the project is a file of the corpus.
		if strings.HasSuffix(at, "link.md") {
			err = os.Symlink("/etc/hostname", full)
		} else {
			err = os.Mkdir(full, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
		if done, err := write(dir, map[string]string{"new.json": "{}"}); err == nil {
			t.Errorf("%s: the run answers %+v", at, done)
		}
		if _, err := os.Stat(filepath.Join(dir, "new.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: the run wrote before it ended: %v", at, err)
		}
	}
}

// The migration of values of another type: what is no map or list stays for the loader to name, and a server without
// a usable target is left out. The body it is given is not changed.
func TestTheMigrationOfOddValues(t *testing.T) {
	for old, want := range map[string]string{
		`{"families": ["a"], "settings": "s", "family": "f"}`:                   `{"families": ["a"], "settings": "s", "family": "f"}`,
		`{"family": {"a": "text"}}`:                                             `{"family": {"a": "text"}}`,
		`{"settings": {"enabled_plugins": "a", "enabled_plugin": {"b": true}}}`: `{"settings": {"enabled_plugins": "a", "enabled_plugin": {"b": true}}}`,
		`{"family": {"a": {"bundle": "b", "mcp_server": "x", "server": "y"}}}`:  `{"family": {"a": {"bundle": "b", "mcp_server": "x", "server": "y"}}}`,
		`{"families": {"a": "text"}}`:                                           `{"family": {"a": "text"}}`,
		`{"families": {"a": {"bundle": "b", "keyword": ["new"], "keywords": ["old"], "profile": ["user"], "profiles": ["developer"]}}}`: `{"family": {"a": {
			"bundle": "b", "category": "images", "keyword": ["new"], "profile": ["user"]}}}`,
		`{"family": {"a": {"bundle": "b", "mcp_servers": ["text", {"url": "https://example.org"}, {"name": "u", "url": 5}, {"name": "e", "url": ""},
			{"name": "c", "command": 5}, {"name": "f", "command": ""}, {"name": "g", "command": "tool", "args": []}, {"name": "h", "command": "tool", "args": "x"}]}}}`: `{"family": {"a": {
			"bundle": "b", "mcp_server": {"g": {"command": "tool"}, "h": {"command": "tool"}}}}}`,
		`{"family": {"a": {"bundle": "b", "mcp_servers": {"x": "text", "y": {}, "z": {"command": "tool"}}}}}`: `{"family": {"a": {"bundle": "b", "mcp_server": {"z": {"command": "tool"}}}}}`,
		`{"family": {"a": {"bundle": "b", "server": {"t": "text", "n": {}, "l": {"argv": []}, "s": {"argv": "x"}, "o": {"argv": ["tool"]}}}}}`: `{"family": {"a": {
			"bundle": "b", "mcp_server": {"o": {"command": "tool"}}}}}`,
	} {
		var body, before, wanted spec.Opaque
		if err := errors.Join(json.Unmarshal([]byte(old), &body), json.Unmarshal([]byte(old), &before), json.Unmarshal([]byte(want), &wanted)); err != nil {
			t.Fatal(err)
		}
		got, change := migrateBody(body)
		if !reflect.DeepEqual(got, wanted) {
			t.Errorf("%s\nbecomes %v, want %v; the change is %q", old, got, wanted, change)
		}
		if _, ok := before["families"]; ok && !reflect.DeepEqual(body, before) {
			t.Errorf("%s\nchanged to %v", old, body)
		}
	}
}

// Each rewrite is named once, in the order it is made.
func TestTheMigrationNamesEachRewrite(t *testing.T) {
	var body spec.Opaque
	if err := json.Unmarshal([]byte(`{"name": "n", "version": "1.0.0", "settings": {"source_path": ".", "hooks": [], "enabled_plugins": ["charly-a@n"]},
		"families": {"a": {"version": "1.0.0", "keyword": [], "keywords": [], "profiles": [], "mcp_servers": [], "server": {}}}}`), &body); err != nil {
		t.Fatal(err)
	}
	_, change := migrateBody(body)
	want := []string{
		"name -> imprint", "version removed", "families -> family", "settings.source_path removed", "settings.hooks removed",
		"settings.enabled_plugins -> enabled_family", "family.a: version removed", "family.a: keywords merged into keyword",
		"family.a: profiles -> profile", "family.a: bundle = charly-a", "family.a: mcp_servers -> mcp_server", "family.a: server -> mcp_server",
	}
	if !slices.Equal(change, want) {
		t.Errorf("the change is %q, want %q", change, want)
	}
}

// The rule names all families that share a bundle, in the order of their names, and refuses a body of another shape.
func TestTheRuleNamesEachFamilyOfASharedBundle(t *testing.T) {
	shared := map[string]any{}
	names := strings.Split("a b c d e f g h i j", " ")
	for _, name := range names {
		shared[name] = map[string]any{"bundle": "one"}
	}
	broken, err := rules(t.Context(), spec.ValidateInput{Body: spec.Opaque{"family": shared}})
	if want := "the families " + strings.Join(names, ", ") + ` all install as the bundle "one" (D-VAL-28)`; err != nil || !slices.Equal(broken, []string{want}) {
		t.Errorf("the rule says %q and %v, want %q", broken, err, want)
	}
	if broken, err := rules(t.Context(), spec.ValidateInput{Body: spec.Opaque{"family": 5}}); err == nil {
		t.Errorf("a body of another shape: %q", broken)
	}
}

// What core or the project refuses is the command's error.
func TestTheCommandEndsWithTheErrorOfItsStep(t *testing.T) {
	dir, l := t.TempDir(), newLoad(t)
	host := &corpusHost{nodes: l.nodes}
	plugin := plugintest.Start(t, "./cmd/serve", host)
	says := func(want string) {
		t.Helper()
		if said := called(t, plugin, fmt.Sprintf(`{"directory":%q,"repo_root":%q,"config":{"generate":{}}}`, dir, dir)); !strings.Contains(said, want) {
			t.Errorf("the command says %q, not %q", said, want)
		}
	}
	says("no content ")
	host.content = l.text
	put(t, dir, map[string]string{"core/skills/own/SKILL.md": "Mine.\n"})
	says("core/skills/own/SKILL.md is there and is not generated")
	host.nodes = spec.NodeSet{}
	says("this one has 0")
	host.nodes = nil
	says("no nodes")
}
