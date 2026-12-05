package marketplace

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// prune.go — the generated-artifact boundary. `scanGenerated` returns every canonical path that
// is CURRENTLY generated on disk: header-carrying markdown under the owned corpus trees
// (<out>/<family>/skills + agents) and the known JSON paths (per-family plugin.json/.mcp.json +
// the marketplace root manifests). The boundary is content (the header) for markdown and
// known-path + existence for JSON — never location inference.
// Hand-authored files (README.md, LICENSE, scripts/, kimi-user-config.toml) carry no
// header and sit outside the known paths, so they are preserved. `generate` deletes the scanned
// set before writing; `drift` flags a scanned path absent from the emissions map as stale.
//
// The family dirs are read from DISK (familyDirs), not from the declared families: a family the
// emission no longer declares is scanned too, so a removed family's generated artifacts are
// pruned (generate) or reported (drift) rather than left as orphans.

func pruneGenerated(out string) error {
	paths, err := scanGenerated(out)
	if err != nil {
		return err
	}
	dirs, err := familyDirs(out)
	if err != nil {
		return err
	}
	for _, rel := range paths {
		if err := os.Remove(filepath.Join(out, filepath.FromSlash(strings.TrimPrefix(rel, corpusPrefix)))); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	// Sweep empty dirs under every family dir on disk (declared or stale), bottom-up. A family
	// dir holding only a hand-authored README survives; an emptied one is removed.
	for _, name := range dirs {
		removeEmptyTree(filepath.Join(out, name))
	}
	return nil
}

// removeEmptyTree deletes empty directories under dir and then dir itself, bottom-up. A
// non-empty dir (a hand-authored README sitting beside generated artifacts) is left untouched.
func removeEmptyTree(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			removeEmptyTree(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(dir) // only succeeds when empty
}

// familyDirs lists the corpus family directories present under outDir: a top-level dir
// carrying the generated plugin manifest (`.claude-plugin/plugin.json` or
// `.codex-plugin/plugin.json`), the artifact the generator writes for every emitted family.
// A source tree with a `skills/` but no manifest is NOT a corpus family and is never
// touched. The emission set is the declared families; a dir the emission no longer declares
// is scanned too, so a removed family's generated artifacts are pruned (generate) or
// reported (drift) rather than left as orphans.
func familyDirs(outDir string) ([]string, error) {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		for _, dir := range []string{".claude-plugin", ".codex-plugin"} {
			if _, err := os.Stat(filepath.Join(outDir, e.Name(), dir, "plugin.json")); err == nil {
				names = append(names, e.Name())
				break
			}
		}
	}
	return names, nil
}

// scanGenerated lists the canonical paths of every currently-generated artifact that EXISTS
// under outDir. The generator writes the corpus and nothing else, so there is no second tree to
// scan.
func scanGenerated(outDir string) ([]string, error) {
	var out []string
	addCorpus := func(rel string) {
		if _, err := os.Stat(filepath.Join(outDir, filepath.FromSlash(strings.TrimPrefix(rel, corpusPrefix)))); err == nil {
			out = append(out, rel)
		}
	}
	dirs, err := familyDirs(outDir)
	if err != nil {
		return nil, err
	}
	// 1. header-scanned markdown trees: <out>/<family>/skills + agents.
	for _, name := range dirs {
		for _, sub := range []string{"skills", "agents"} {
			dir := filepath.Join(outDir, name, sub)
			if _, err := os.Stat(dir); err != nil {
				continue
			}
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				b, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if hasGeneratedHeader(b) {
					out = append(out, corpusPrefix+fileKey(outDir, path))
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	// 2. known JSON paths per family + the marketplace root.
	for _, name := range dirs {
		addCorpus("plugins/" + name + "/.claude-plugin/plugin.json")
		addCorpus("plugins/" + name + "/.codex-plugin/plugin.json")
		addCorpus("plugins/" + name + "/.mcp.json")
	}
	addCorpus("plugins/.claude-plugin/marketplace.json")
	addCorpus("plugins/.agents/plugins/marketplace.json")
	addCorpus("plugins/kimi.plugin.json")
	addCorpus("plugins/package.json")
	addCorpus("plugins/profiles.json")
	addCorpus("plugins/DISPATCHER.md")
	addCorpus("plugins/.well-known/skills/index.json")
	return out, nil
}

func bytesEqual(a, b []byte) bool { return bytes.Equal(a, b) }
