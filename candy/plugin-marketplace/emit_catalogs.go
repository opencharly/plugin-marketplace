package marketplace

// emit_catalogs.go — the additional per-harness catalog the marketplace root ships:
//
//   - package.json — the pi package manifest (the pi.dev package gallery is npm-based; a git
//     source is installed per-project from .pi/settings.json's packages array and reconciled to a
//     pinned ref). The `pi` key declares the skills resource; the `./*/skills` glob covers every
//     family at the marketplace root. The `pi-package` keyword is the gallery discoverability tag.
//
// It is a corpus-root manifest — it lives at the marketplace repo root, never in charly.

// piPackageJSON is the pi package manifest (pi docs: packages.md "Creating a Pi Package").
type piPackageJSON struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Keywords    []string   `json:"keywords"`
	Pi          piManifest `json:"pi"`
}

type piManifest struct {
	Skills []string `json:"skills"`
}

func emitCatalogs(em emissions, ks *kindSet) {
	em["plugins/package.json"] = mustJSON(buildPiPackage(ks))
}

func buildPiPackage(ks *kindSet) piPackageJSON {
	return piPackageJSON{
		Name:        "opencharly-marketplace",
		Description: ks.Marketplace.Description,
		Keywords:    []string{"pi-package"},
		Pi:          piManifest{Skills: []string{"./*/skills"}},
	}
}
