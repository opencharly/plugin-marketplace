package schema

import "github.com/opencharly/spec/schema"

// #MarketplaceSubcommand — the arguments of `charly marketplace` as they were typed, after the word.
#MarketplaceSubcommand: {args?: [...schema.#Text]}

// #MarketplaceGenerated — what `marketplace generate --format json` prints: how many files the corpus has,
// and the paths below the project it wrote and removed.
#MarketplaceGenerated: {
	files!:   int & >0
	written!: [...schema.#RelPath]
	removed!: [...schema.#RelPath]
}
