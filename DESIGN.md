# DESIGN.md — plugin-marketplace: the word `marketplace`

The umbrella `DESIGN.md` holds the laws and the rules general to every word. This file holds the design of
the word `marketplace`, which this repository serves. Its rules have ids of their own, `D-MARKETPLACE-<n>`.

**D-MARKETPLACE-1 The word `marketplace` is a corpus of skills and agent definitions as the harnesses'
installers see it, in two roles:** the kind `marketplace`, which says what the marketplace is called, who
keeps it and which families of skills it has, and the command `charly marketplace generate`, which writes
the marketplace's files into the project.

**D-MARKETPLACE-2 A marketplace node writes its `description`, `caption`, `imprint`, `keeper`, `codebase`
and `license`; `codebase` is the repository the corpus is published in, which the installers fetch.** It may
add `homepage` and `settings` (the families a harness enables, by key). `family` maps a name to a family:
its `bundle` (the first segment of `/<bundle>:<moniker>` a harness installs it as), and optional `caption`,
`category` (`development` unless written), `description`, `keyword`, `profile` and `mcp_server` entries, the
MCP servers the family ships to a harness. The monikers, file paths and corpus metadata are fields the
author writes; nothing is taken from the name of the node.

**D-MARKETPLACE-3 The corpus is every `skill:` node of the project that holds the marketplace node and of
the projects its own `import:` names, each in the `family` it names.** A project that only an imported
project imports adds nothing. Each skill needs a `family` the marketplace declares, and each declared family
needs at least one skill or agent definition.

**D-MARKETPLACE-4 Two families with one `bundle` are refused naming both, and so are two skills of one
family with one moniker and two agent definitions of one family with one moniker, within one project or for
one corpus.** The refusal comes before anything is written.

**D-MARKETPLACE-5 `charly marketplace generate` writes the files of the corpus into the project and prints
each file it wrote or removed.** A run changes only the files that differ and removes the pages of a skill
that is gone. The command's own files at the root of the project it overwrites; below a family, a page is
the command's when its first line below the frontmatter is the `GENERATED` banner, and its manifests are when
their directory holds such a page. It never changes or removes any other file, so a plugin the author wrote
stays; when a file of the author stands where a file of a family belongs, the command stops before it
changes anything.

**D-MARKETPLACE-6 The marketplace takes each skill's file and its `references/` folder as a value from the
load's node store, with their digests, and opens none of these files itself.**

## Shapes

`schema/marketplace.cue` holds `#Marketplace`, `#MarketplaceSettings` and `#MarketplaceFamily`;
`schema/command.cue` holds `#MarketplaceSubcommand` and `#MarketplaceGenerated`.
