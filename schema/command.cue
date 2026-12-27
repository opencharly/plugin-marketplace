package schema

import "github.com/opencharly/spec/schema"

// The commands of `charly marketplace` after its word (D-CLI-8): one, `generate`.
#MarketplaceSubcommand: schema.#CommandTable & {
	// Write the corpus of the project's marketplace into the project.
	generate: {deadline: "10m", argument: close({})}
}

// #MarketplaceGenerated — what `marketplace generate --format json` prints: how many files the corpus has,
// and the paths below the project it wrote and removed.
#MarketplaceGenerated: {
	files!:   int & >0
	written!: [...schema.#RelPath]
	removed!: [...schema.#RelPath]
}
