package schema

import "list"
import "github.com/opencharly/spec/schema"

// #Marketplace — a corpus of skills and hooks as the harnesses' installers see it.
#Marketplace: {
	description!: schema.#Text
	caption!:     schema.#Text // D-KIND-6: the words a harness shows for the marketplace
	imprint!:     schema.#Name // D-KIND-6: the name its corpus is distributed under to the harnesses' installers
	keeper!:      schema.#Text // D-KIND-6: who answers for the corpus
	codebase!:    schema.#Repo // D-KIND-6: the repository the corpus is published in, which the installers fetch (D-REF-3)
	homepage?:    schema.#Url  // D-KIND-6: the page a harness links for the marketplace
	license!:     schema.#Text // D-KIND-6: the license the corpus is published under
	family!:      {[schema.#Name]: #MarketplaceFamily}
	settings?:    #MarketplaceSettings
}

#MarketplaceSettings: {enabled_family?: schema.#NameSet} // the families a harness enables, by key

// #McpServerRow — one entry of a family's `.mcp.json`: the server's own launch spec.
#McpServerRow: {command?: schema.#Text, arg?: schema.#TextSet, env?: {[schema.#EnvName]: schema.#Text}, url?: schema.#Url}

#MarketplaceFamily: {
	bundle!:      schema.#Name              // D-KIND-6: the family as a harness installs it: the first segment of `/<bundle>:<moniker>`
	caption?:     schema.#Text              // the words a harness shows for the family
	category:     *"development" | schema.#SkillCategoryWord
	mcp_server?:  {[schema.#Name]: #McpServerRow}
	description?: schema.#Text
	keyword?:     schema.#TextSet
	profile?:     [...or(_profileWord)] & list.UniqueItems()
	server?:      {[schema.#Name]: #Server} // the MCP servers the family ships to a harness
}

_profile:     {developer: {}, user: {}, container: {}}
_profileWord: [for w, _ in _profile {w}]

#ServerAlt: {
	url:  {url!: schema.#Url}
	argv: {argv!: [...schema.#Text]}
}
#Server: or([for _, a in #ServerAlt {a}])
