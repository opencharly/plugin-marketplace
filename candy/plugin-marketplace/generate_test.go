package marketplace

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// generate_test.go — the generate → drift proof on a realistic fixture: a marketplace entity, a
// per-candy skill, a concept-candy skill, hook entities, an existing .claude/settings.json with
// hand-owned keys, and a CLAUDE.md with the dispatcher markers. generate() writes every artifact;
// drift() is a no-op on the fresh output; a mutation makes drift fail (fail-closed).

const fixtureMarketplace = `marketplace:
    marketplace:
        name: charly-plugins
        version: 3.2.0
        description: Test marketplace.
        families:
            infrastructure:
                category: images
                description: Infrastructure services.
                keywords: [postgresql, infra]
                profiles: [user]
            core:
                category: commands
                description: Runtime verbs.
                profiles: [user]
`

const fixturePostgres = `postgresql:
    candy:
        version: 2026.218.1200
        description: Postgres 16 + contrib.
        plan:
            - check: /usr/bin/postgres exists
postgresql-skill:
    skill:
        name: postgresql
        family: infrastructure
        owner: postgresql
        description: Use when working with postgresql.
        content: |
            # Postgresql
            Start, configure, and probe postgresql.
        references:
            - name: configuration
              content: |
                # Configuration
                PGDATA lives under /var/lib/postgresql/data.
        triggers:
            - "postgres / postgresql / pg"
`

const fixtureCoreSkill = `charly-core:
    candy:
        version: 2026.218.1200
        description: Concept candy owning the core command skills.
        plan:
            - check: /bin/true
              command: "true"
charly-status-skill:
    skill:
        name: charly-status
        family: core
        owner: charly-core
        description: Show charly status.
        content: |
            # charly status
            Report pod health.
        triggers:
            - "charly status / status of a pod"
`

const fixtureHook = `charly-hooks:
    candy:
        version: 2026.218.1200
        description: Concept candy owning the harness gate hooks.
        plan:
            - check: /bin/true
              command: "true"
pre-commit-gate:
    hook:
        name: pre-commit-gate.sh
        trigger: PreToolUse
        matcher: Bash
        content: |
            #!/bin/bash
            # the pre-commit discipline gate
            exit 0
gitcmd:
    hook:
        name: gitcmd.py
        content: |
            # AUX file — not wired into settings.json
            pass
`

const fixtureSettings = `{
  "permissions": {
    "allow": ["Bash(charly check run:*)"]
  },
  "enabledPlugins": {
    "charly-core@charly-plugins": true,
    "claude-md-management@claude-plugins-official": true
  },
  "extraKnownMarketplaces": {
    "charly-plugins": {"source": {"source": "directory", "path": "./plugins"}}
  },
  "hooks": {
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "bash $CLAUDE_PROJECT_DIR/.claude/hooks/pre-commit-gate.sh"}]}
    ]
  }
}
`

const fixtureClaudeMD = `# Test

Intro.

<!-- BEGIN GENERATED SKILL DISPATCHER -->
stale row
<!-- END GENERATED SKILL DISPATCHER -->

Footer.
`

func writeFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("candy/charly-marketplace/charly.yml", fixtureMarketplace)
	write("candy/postgresql/charly.yml", fixturePostgres)
	write("candy/charly-core/charly.yml", fixtureCoreSkill)
	write("candy/charly-hooks/charly.yml", fixtureHook)
	write(".claude/settings.json", fixtureSettings)
	write("CLAUDE.md", fixtureClaudeMD)
	return dir
}

func TestGenerateThenDriftIsClean(t *testing.T) {
	dir := writeFixture(t)
	if err := generate(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("generate: %v", err)
	}
	assertFile(t, dir, "plugins/infrastructure/skills/postgresql/SKILL.md",
		"name: postgresql", "Use when working with postgresql.", "# Postgresql")
	assertFile(t, dir, "plugins/infrastructure/skills/postgresql/references/configuration.md",
		"# Configuration")
	assertFile(t, dir, "plugins/core/skills/charly-status/SKILL.md", "name: charly-status")
	assertFile(t, dir, "plugins/infrastructure/.claude-plugin/plugin.json", "charly-infrastructure")
	assertFile(t, dir, "plugins/.claude-plugin/marketplace.json", "charly-plugins", "charly-core")
	assertFile(t, dir, "plugins/profiles.json", "charly-infrastructure")
	assertFile(t, dir, "plugins/.agents/plugins/marketplace.json", "charly-plugins", "./core", "INSTALLED_BY_DEFAULT")
	assertFile(t, dir, "plugins/package.json", "opencharly-marketplace", "pi-package", "./*/skills")
	// The Kimi plugin manifest is NOT emitted: Kimi is not a supported harness
	// (opencharly/opencharly#1440). This assertion fails on the base tree, where the
	// emitter still writes it.
	if _, err := os.Stat(filepath.Join(dir, "plugins/kimi.plugin.json")); !os.IsNotExist(err) {
		t.Fatalf("plugins/kimi.plugin.json must not be emitted (stat err = %v)", err)
	}
	// The R0 dispatcher projection: every skill entity with `triggers:` contributes one row
	// pointing at its canonical `/charly-<family>:<name>` reference. The fixture carries the
	// markers hand-written in CLAUDE.md (an INPUT the generator must not touch) and the
	// generated artifact here is DISPATCHER.md.
	assertFile(t, dir, "plugins/DISPATCHER.md",
		dispatcherBegin, dispatcherEnd,
		"| postgres / postgresql / pg | `/charly-infrastructure:postgresql` |",
		"| charly status / status of a pod | `/charly-core:charly-status` |")
	// The opencode skills index mirrors the corpus's skill files under the flat
	// `<name>/<file>` layout opencode's skills.urls expects.
	assertFile(t, dir, "plugins/.well-known/skills/index.json",
		`"name": "postgresql"`,
		`"files": [
        "SKILL.md",
        "references/configuration.md"
      ]`,
		`"name": "charly-status"`, `"version": "3.2.0"`)
	// per-plugin manifests carry NO version field (commit-SHA versioning — Claude Code docs).
	for _, rel := range []string{"plugins/core/.claude-plugin/plugin.json", "plugins/infrastructure/.claude-plugin/plugin.json"} {
		if strings.Contains(readFile(t, dir, rel), `"version"`) {
			t.Fatalf("%s must not carry a version field (commit-SHA versioning):\n%s", rel, readFile(t, dir, rel))
		}
	}
	// The generator writes the CORPUS AND NOTHING ELSE. It formerly also emitted charly's
	// harness surface — .claude/hooks/*, a .claude/settings.json merge and the R0 dispatcher
	// splice — an unrelated second job that forced root to be a charly checkout. These
	// assertions are the inverse of the ones they replace: nothing may appear outside out.
	// Hooks were CREATED by the generator, so they must now be absent entirely.
	assertNotWritten(t, dir, ".claude/hooks/pre-commit-gate.sh")
	assertNotWritten(t, dir, ".claude/hooks/gitcmd.py")
	// settings.json and CLAUDE.md are fixture INPUTS the generator used to rewrite in place;
	// existence proves nothing, so assert they come back byte-identical instead.
	assertUnchanged(t, dir, ".claude/settings.json", fixtureSettings)
	assertUnchanged(t, dir, "CLAUDE.md", fixtureClaudeMD)
	// settings.json is untouched now, so the hand-owned keys survive trivially — asserted
	// here as a regression guard on the fixture itself.
	settings := readFile(t, dir, ".claude/settings.json")
	if !strings.Contains(settings, `"permissions"`) || !strings.Contains(settings, `"claude-md-management@claude-plugins-official"`) {
		t.Fatalf("settings.json lost hand-owned keys:\n%s", settings)
	}

	// drift on the fresh output is a no-op (fail-closed gate).
	if err := drift(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("drift after generate must be clean: %v", err)
	}
}

// The success line is a CLAIM about what drift compared, and it is the claim the tool got wrong:
// it read "match the committed tree" while comparing bytes on disk, so it printed a git fact on a
// working tree `git status` called dirty. This fixture proves the semantics and not just the
// wording — it is a t.TempDir() that is never `git init`'d, so a check that consulted git could
// not report clean here at all, and the assertion fails the moment the message claims one.
func TestDriftCleanMessageNamesWhatItCompared(t *testing.T) {
	dir := writeFixture(t)
	if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
		t.Fatalf("fixture must NOT be a git repository — that is what makes this test discriminating: %v", err)
	}
	if err := generate(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("generate: %v", err)
	}
	var driftErr error
	out := captureStdout(t, func() { driftErr = drift(dir, filepath.Join(dir, "plugins")) })
	if driftErr != nil {
		t.Fatalf("drift after generate must be clean: %v", driftErr)
	}
	for _, want := range []string{"on disk match their sources", "regeneration is a no-op"} {
		if !strings.Contains(out, want) {
			t.Fatalf("clean message must state what was compared (%q), got: %q", want, out)
		}
	}
	if strings.Contains(out, "committed") {
		t.Fatalf("clean message must claim nothing about commit state — drift never reads git; got: %q", out)
	}
}

// captureStdout collects what fn writes to os.Stdout. fn must not call t.Fatal — record the error
// and assert after the return, or the restore below is skipped by runtime.Goexit.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	collected := make(chan string, 1)
	go func() {
		var b strings.Builder
		_, _ = io.Copy(&b, r)
		collected <- b.String()
	}()
	fn()
	os.Stdout = orig
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out := <-collected
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDriftFailsClosedOnMutation(t *testing.T) {
	dir := writeFixture(t)
	if err := generate(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Mutate a generated artifact — drift must FAIL.
	path := filepath.Join(dir, "plugins", "core", "skills", "charly-status", "SKILL.md")
	cur, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("MUTATED\n"), cur...), 0o644); err != nil {
		t.Fatal(err)
	}
	err = drift(dir, filepath.Join(dir, "plugins"))
	if err == nil {
		t.Fatal("drift must fail after a mutation to a generated artifact")
	}
	if !strings.Contains(err.Error(), "core/skills/charly-status/SKILL.md") {
		t.Fatalf("drift error must name the drifted artifact, got: %v", err)
	}
}

func TestGeneratePrunesRemovedSkill(t *testing.T) {
	dir := writeFixture(t)
	if err := generate(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Remove the postgresql skill from the fixture — the SKILL.md must disappear. The family
	// then publishes nothing, which the reverse check refuses, so the retirement drops the
	// family from the map too.
	path := filepath.Join(dir, "candy", "postgresql", "charly.yml")
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(fixturePostgres, fixtureSkillBlock, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	mp := filepath.Join(dir, "candy", "charly-marketplace", "charly.yml")
	cur, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	dead := `            infrastructure:
                category: images
                description: Infrastructure services.
                keywords: [postgresql, infra]
                profiles: [user]
`
	if !strings.Contains(string(cur), dead) {
		t.Fatalf("fixture no longer carries the infrastructure family:\n%s", string(cur))
	}
	if err := os.WriteFile(mp, []byte(strings.Replace(string(cur), dead, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(dir, filepath.Join(dir, "plugins")); err != nil {
		t.Fatalf("regenerate after skill removal: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "plugins", "infrastructure", "skills", "postgresql", "SKILL.md")); !os.IsNotExist(err) {
		t.Fatalf("removed skill's SKILL.md must be pruned (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "plugins", "infrastructure")); !os.IsNotExist(err) {
		t.Fatalf("the emptied family dir must be pruned (err=%v)", err)
	}
}

func assertFile(t *testing.T, dir, rel string, wants ...string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	s := string(b)
	for _, w := range wants {
		if !strings.Contains(s, w) {
			t.Fatalf("%s missing %q:\n%s", rel, w, s)
		}
	}
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(b)
}

// fixtureSkillBlock is the skill node portion of fixturePostgres, for the prune test.
const fixtureSkillBlock = `
postgresql-skill:
    skill:
        name: postgresql
        family: infrastructure
        owner: postgresql
        description: Use when working with postgresql.
        content: |
            # Postgresql
            Start, configure, and probe postgresql.
        references:
            - name: configuration
              content: |
                # Configuration
                PGDATA lives under /var/lib/postgresql/data.
        triggers:
            - "postgres / postgresql / pg"
`

// TestGenerateSplitOut proves the cutover shape: the corpus lands under --out with the legacy
// "plugins/" prefix stripped, and NOTHING is written outside it — the standalone-marketplace
// invocation (`charly marketplace generate --root <corpus> --out <corpus>`).
func TestGenerateSplitOut(t *testing.T) {
	dir := writeFixture(t)
	out := filepath.Join(dir, "marketplace")
	if err := generate(dir, out); err != nil {
		t.Fatalf("generate: %v", err)
	}
	// Corpus under out, prefix-free.
	assertFile(t, out, "core/skills/charly-status/SKILL.md", "name: charly-status")
	assertFile(t, out, "infrastructure/.claude-plugin/plugin.json", "charly-infrastructure")
	assertFile(t, out, ".claude-plugin/marketplace.json", "charly-plugins")
	assertFile(t, out, ".agents/plugins/marketplace.json", "./core")
	assertFile(t, out, "package.json", "opencharly-marketplace")
	assertFile(t, out, "profiles.json", "charly-infrastructure")
	assertFile(t, out, "DISPATCHER.md", dispatcherBegin,
		"| postgres / postgresql / pg | `/charly-infrastructure:postgresql` |")
	assertFile(t, out, ".well-known/skills/index.json", `"name": "postgresql"`)
	// The setup launcher is gone: it existed only to run generation LOCALLY from a charly
	// checkout, which is the workflow this cutover removes. Generation runs in the
	// marketplace repo's own GitHub workflow.
	assertNotWritten(t, out, "setup")
	// Nothing is written outside the corpus any more.
	assertNotWritten(t, dir, ".claude/hooks/pre-commit-gate.sh")
	assertUnchanged(t, dir, ".claude/settings.json", fixtureSettings)
	assertFile(t, dir, "CLAUDE.md", "BEGIN GENERATED SKILL DISPATCHER")
	if _, err := os.Stat(filepath.Join(dir, "plugins")); !os.IsNotExist(err) {
		t.Fatalf("legacy <root>/plugins must not exist when --out is given (err=%v)", err)
	}
	// drift against the split trees is a no-op.
	if err := drift(dir, out); err != nil {
		t.Fatalf("drift after split generate must be clean: %v", err)
	}
}

// assertNotWritten fails if the generator produced a path it must no longer touch. The
// generator's only job is the marketplace corpus under --out; anything it writes outside that
// (charly's .claude/ surface, the CLAUDE.md/AGENTS.md dispatcher splice, the setup launcher) is
// the second job this cutover deleted.
// assertUnchanged fails if the generator modified a file it was given as input. The old
// emitters rewrote .claude/settings.json and spliced CLAUDE.md in place; both must now come
// back exactly as written.
func assertUnchanged(t *testing.T, base, rel, want string) {
	t.Helper()
	if got := readFile(t, base, rel); got != want {
		t.Fatalf("%s was modified — the generator must emit the corpus and nothing else:\n%s", rel, got)
	}
}

func assertNotWritten(t *testing.T, base, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(rel))); err == nil {
		t.Fatalf("%s was written — the generator must emit the corpus and nothing else", rel)
	}
}

// orderManifestInline is one skill with THREE references whose DOCUMENT order is not alphabetical.
// The entity form used to emit them in this order; the file form emits them in stem order, so the
// same skill reordered its own entry in .well-known/skills/index.json just by moving house.
const orderManifestInline = `marketplace:
    marketplace:
        name: charly-plugins
        version: 3.2.0
        description: Ordering fixture.
        families:
            internals:
                category: development
                description: Internals.
                keywords: [internals]
                profiles: [user]
order-demo:
    candy:
        description: Fixture candy owning one skill.
        plan:
            - check: the fixture is present
              command: "true"
alpha-skill:
    skill:
        name: alpha
        family: internals
        owner: order-demo
        description: Fixture skill.
        content: |
            # alpha

            Body.
        references:
            - name: zulu
              content: |
                # Zulu
            - name: alpha
              content: |
                # Alpha
            - name: mike
              content: |
                # Mike
`

// orderManifestFiles is the same node in the wave's END state: prose and references deleted, so the
// files beside the skill are the only source.
const orderManifestFiles = `marketplace:
    marketplace:
        name: charly-plugins
        version: 3.2.0
        description: Ordering fixture.
        families:
            internals:
                category: development
                description: Internals.
                keywords: [internals]
                profiles: [user]
order-demo:
    candy:
        description: Fixture candy owning one skill.
        plan:
            - check: the fixture is present
              command: "true"
alpha-skill:
    skill:
        name: alpha
        family: internals
        owner: order-demo
`

// TestGenerate_IndexFilesOrderIsCanonicalAcrossTheMove is the byte comparison the relocation's
// central invariant rests on: the SAME skill, once with its prose inline and once with it extracted
// to .agents/skills, must emit the SAME .well-known/skills/index.json — because that artifact is
// built from `s.References` order, and the two source forms do not agree on that order unless the
// model canonicalizes it (opencharly/plugin-marketplace#28).
//
// The fixture's document order (zulu, alpha, mike) is deliberately NOT alphabetical, so a model that
// lets the source form decide fails here whichever form it prefers.
func TestGenerate_IndexFilesOrderIsCanonicalAcrossTheMove(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("candy/order/charly.yml", orderManifestInline)

	// Form A — the prose is still inline.
	if err := generate(root, filepath.Join(root, "out-inline")); err != nil {
		t.Fatalf("generate (inline form): %v", err)
	}
	inline := readFile(t, filepath.Join(root, "out-inline"), ".well-known/skills/index.json")

	// The move: extract writes the files, then the node loses its prose — the wave's end state.
	if err := extract(root); err != nil {
		t.Fatalf("extract: %v", err)
	}
	write("candy/order/charly.yml", orderManifestFiles)

	// Form B — the prose is read from the files.
	if err := generate(root, filepath.Join(root, "out-files")); err != nil {
		t.Fatalf("generate (file form): %v", err)
	}
	files := readFile(t, filepath.Join(root, "out-files"), ".well-known/skills/index.json")

	if inline != files {
		t.Errorf("the corpus is not byte-identical across the move:\n  inline %q\n  files  %q", inline, files)
	}

	// And the order is CANONICAL, not merely equal.
	var idx opencodeIndex
	if err := json.Unmarshal([]byte(files), &idx); err != nil {
		t.Fatalf("decode index.json: %v", err)
	}
	if len(idx.Skills) != 1 {
		t.Fatalf("index.json lists %d skills, want 1", len(idx.Skills))
	}
	want := []string{"SKILL.md", "references/alpha.md", "references/mike.md", "references/zulu.md"}
	if got := idx.Skills[0].Files; !slices.Equal(got, want) {
		t.Errorf("files order = %v, want %v", got, want)
	}
}
