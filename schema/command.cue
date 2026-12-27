package schema

import "github.com/opencharly/spec/schema"

// The corpus of skills a project publishes to the agent harnesses.
#MarketplaceSubcommand: schema.#CommandTable & {
	// Write the corpus of the project's marketplace into the project.
	generate: {deadline: "10m", argument: #MarketplaceGenerateArgument}
}

// #MarketplaceGenerateArgument — what `charly marketplace generate` takes: nothing.
#MarketplaceGenerateArgument: {}

// #FileCount — how many files a corpus has: a number above zero.
#FileCount: int & >0

// #MarketplaceGenerated — what `marketplace generate --format json` prints: how many files the corpus has,
// and the paths below the project it wrote and removed.
#MarketplaceGenerated: {
	files!:   #FileCount
	written!: [...schema.#RelPath]
	removed!: [...schema.#RelPath]
}
