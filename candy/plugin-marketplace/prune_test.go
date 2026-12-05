package marketplace

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPruneRemovesUndeclaredFamilyArtifacts proves the widened boundary: a family dir the
// emission no longer declares has its generated artifacts scanned and removed, while the
// hand-authored README beside them survives (opencharly/pod-charly-hooks#25).
func TestPruneRemovesUndeclaredFamilyArtifacts(t *testing.T) {
	out := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(out, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("stale/skills/gone/SKILL.md", generatedHeader+"\n\n# gone\n")
	write("stale/.claude-plugin/plugin.json", `{"name":"charly-stale"}`)
	write("stale/.codex-plugin/plugin.json", `{"name":"charly-stale"}`)
	write("stale/README.md", "# stale\n\nHand-authored, preserved.\n")

	scanned, err := scanGenerated(out)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"plugins/stale/skills/gone/SKILL.md":       true,
		"plugins/stale/.claude-plugin/plugin.json": true,
		"plugins/stale/.codex-plugin/plugin.json":  true,
	}
	for _, rel := range scanned {
		delete(want, rel)
	}
	if len(want) != 0 {
		t.Fatalf("scanGenerated did not see the stale artifacts: %v (got %v)", want, scanned)
	}

	if err := pruneGenerated(out); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"stale/skills/gone/SKILL.md",
		"stale/.claude-plugin/plugin.json",
		"stale/.codex-plugin/plugin.json",
	} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(rel))); err == nil {
			t.Fatalf("%s survived the prune", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "stale", "README.md")); err != nil {
		t.Fatalf("the hand-authored README was removed: %v", err)
	}
}
