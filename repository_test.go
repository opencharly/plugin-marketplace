package marketplace

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheRepositorySaysWhatThePluginDescribes(t *testing.T) {
	plugintest.Repository(t, plugintest.Start(t, "./cmd/serve", nil))
}

// TestAFamilyTakesTheOneMcpServerShape — a family's MCP servers are the contract's #McpServer: a command
// with its arg and env, or a url, and no second field (D-LAW-1).
func TestAFamilyTakesTheOneMcpServerShape(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{
		"#MarketplaceFamily": {
			`bundle: "shop-build", mcp_server: {charly: {command: "charly", arg: ["mcp", "serve"], env: {A: "b"}}}`: true,
			`bundle: "shop-build", mcp_server: {charly: {url: "https://example.org/mcp"}}`:                          true,
			`bundle: "shop-build", server: {three: {argv: ["tool", "serve"]}}`:                                      false,
			`bundle: "shop-build", mcp_server: {charly: {command: "charly", argv: ["mcp"]}}`:                        false,
			`bundle: "shop-build", mcp_server: {charly: {}}`:                                                        false,
		},
	})
}
