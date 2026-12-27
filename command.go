package marketplace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/spec"
)

// marketplaceCommands is the Go shape of #MarketplaceSubcommand (D-CLI-8): core reads the line by the definition, and
// the one command `generate` takes no arguments.
type marketplaceCommands struct {
	// Write the corpus of the project's marketplace into the project.
	Generate *struct{} `json:"generate"`
}

// run is `charly marketplace generate` (D-CLI-8): core gives the command by name. It asks core for the marketplace
// and the skills of the load, and never searches for them (D-PROTO-21).
func run(ctx context.Context, c sdk.Command, commands marketplaceCommands) error {
	if commands.Generate == nil {
		return fmt.Errorf("marketplace: the call names no command")
	}
	if c.RepoRoot == "" {
		return fmt.Errorf("no project in %s: go to one, or name it with -C <directory>", c.Directory)
	}
	core, err := sdk.ExecutorForInvoke(ctx, "")
	if err != nil {
		return err
	}
	nodes, err := core.Get(ctx, spec.StoreKeyWire{Node: &spec.NodeKey{Kind: []spec.Word{"marketplace", "skill"}}})
	if err != nil {
		return err
	}
	if nodes.Node == nil {
		return fmt.Errorf("core answered the store node with something else")
	}
	files, err := newCorpus(*nodes.Node, func(digest spec.Digest) (string, error) {
		content, err := core.Get(ctx, spec.StoreKeyWire{Content: digest})
		if err != nil {
			return "", err
		}
		if content.Content == nil {
			return "", fmt.Errorf("core answered the content %s with something else", digest)
		}
		text, err := base64.StdEncoding.DecodeString(string(*content.Content))
		return string(text), err
	})
	if err != nil {
		return err
	}
	done, err := write(c.RepoRoot, files)
	if err != nil {
		return err
	}
	if c.Format == "json" {
		return json.NewEncoder(c.Stdout).Encode(done)
	}
	for _, path := range done.Written {
		if _, err := fmt.Fprintln(c.Stdout, "wrote", path); err != nil {
			return err
		}
	}
	for _, path := range done.Removed {
		if _, err := fmt.Fprintln(c.Stdout, "removed", path); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(c.Stdout, "%d files in the corpus, %d written, %d removed\n", done.Files, len(done.Written), len(done.Removed))
	return err
}
