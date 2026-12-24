package marketplace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/alecthomas/kong"

	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/spec"
)

// call is one call of the command.
type call struct {
	sdk.Command
	ctx context.Context
}

// grammar is the whole command.
type grammar struct {
	Generate generate `cmd:"" help:"Write the corpus of the project's marketplace into the project"`
}

func run(ctx context.Context, c sdk.Command) error {
	return sdk.RunInProcCLI("marketplace", &grammar{}, c.Args, kong.Bind(&call{c, ctx}), kong.Writers(c.Stdout, c.Stderr))
}

// generate is `charly marketplace generate`.
type generate struct {
	Format string `enum:"text,json" default:"text" help:"How to print the result: text or json"`
}

// Run asks core for the marketplace and the skills of the load, and never searches for them (D-PROTO-21).
func (g *generate) Run(c *call) error {
	if c.RepoRoot == "" {
		return fmt.Errorf("no project in %s: go to one, or name it with -C <directory>", c.Directory)
	}
	core, err := sdk.ExecutorForInvoke(c.ctx, "")
	if err != nil {
		return err
	}
	nodes, err := core.Get(c.ctx, spec.StoreKeyWire{Node: &spec.NodeKey{Kind: []spec.Word{"marketplace", "skill"}}})
	if err != nil {
		return err
	}
	if nodes.Node == nil {
		return fmt.Errorf("core answered the store node with something else")
	}
	files, err := newCorpus(*nodes.Node, func(digest spec.Digest) (string, error) {
		content, err := core.Get(c.ctx, spec.StoreKeyWire{Content: digest})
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
	if g.Format == "json" {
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
