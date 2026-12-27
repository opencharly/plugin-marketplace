package marketplace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/plugin-marketplace/params"
	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// TestTheCommandIsCalledByItsDefinition — core sends the arguments under the row of the definition, `generate`
// (D-CLI-8). The words as a list, a row the definition does not have, and no row are refused before the command runs.
func TestTheCommandIsCalledByItsDefinition(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", nil)
	for config, want := range map[string]string{
		`{"generate":{}}`:                "no project in /work",
		`{"args":["generate"]}`:          `unknown field "args"`,
		`{"extract":{}}`:                 `unknown field "extract"`,
		`{}`:                             "it names 0 commands, not one",
		`{"generate":{"format":"json"}}`: `unknown field "format"`,
	} {
		stream, err := plugin.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		id := strings.Repeat("a", 32)
		if err := stream.Send(&pb.TerminalFrame{
			CallId:     id,
			HeaderJson: []byte(`{"call_id":"` + id + `","key":"subcommand:marketplace","project":"sha256:` + strings.Repeat("b", 64) + `","deadline":"1m"}`),
			InputJson:  []byte(`{"directory":"/work","config":` + config + `}`),
		}); err != nil {
			t.Fatal(err)
		}
		if err := stream.CloseSend(); err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		for {
			frame, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				said.WriteString(err.Error())
				break
			}
			var m struct {
				Chunk struct{ Data []byte }
			}
			if err := json.Unmarshal(frame.GetStreamJson(), &m); err != nil {
				t.Fatal(err)
			}
			said.Write(m.Chunk.Data)
		}
		if !strings.Contains(said.String(), want) {
			t.Errorf("the config %s: %q, not %q", config, said.String(), want)
		}
	}
}

// corpusHost answers the two store rows the command asks core for: the nodes of the kinds, and each file by its
// digest.
type corpusHost struct {
	pb.UnimplementedCharlyServer
	nodes   spec.NodeSet
	content map[spec.Digest]string
}

func (h *corpusHost) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	var key spec.StoreKeyWire
	if err := json.Unmarshal(in.GetGet(), &key); err != nil {
		return nil, err
	}
	var value spec.StoreValueWire
	switch {
	case key.Node != nil:
		nodes := h.nodes
		value.Node = &nodes
	case key.Content != "":
		text, ok := h.content[key.Content]
		if !ok {
			return nil, fmt.Errorf("no content %s", key.Content)
		}
		encoded := spec.Base64(base64.StdEncoding.EncodeToString([]byte(text)))
		value.Content = &encoded
	default:
		return nil, fmt.Errorf("unexpected store key %s", in.GetGet())
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return &pb.GetOutput{Get: raw}, nil
}

// TestTheCommandPrintsWhatItWroteAndRemoved (C8, D-CLI-4): `generate` writes the corpus, prints each file it wrote
// in the text form and removes the pages of a skill that is gone, naming them; with `--format json` it prints the
// #MarketplaceGenerated value, with the files count and the written and removed paths.
func TestTheCommandPrintsWhatItWroteAndRemoved(t *testing.T) {
	l := newLoad(t)
	plugin := plugintest.Start(t, "./cmd/serve", &corpusHost{nodes: l.nodes, content: l.text})
	run := func(format string) (string, string) {
		t.Helper()
		dir := t.TempDir()
		gone := filepath.Join(dir, "core/skills/gone/SKILL.md")
		if err := os.MkdirAll(filepath.Dir(gone), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gone, []byte("---\nname: gone\n---\n\n"+banner+"\n\nGone.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		stream, err := plugin.Run(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		id := strings.Repeat("b", 32)
		input := fmt.Sprintf(`{"directory":%q,"repo_root":%q,"config":{"generate":{}}}`, dir, dir)
		if format != "" {
			input = fmt.Sprintf(`{"directory":%q,"repo_root":%q,"format":%q,"config":{"generate":{}}}`, dir, dir, format)
		}
		if err := stream.Send(&pb.TerminalFrame{
			CallId:     id,
			HeaderJson: []byte(`{"call_id":"` + id + `","key":"subcommand:marketplace","project":"sha256:` + strings.Repeat("c", 64) + `","deadline":"1m"}`),
			InputJson:  []byte(input),
		}); err != nil {
			t.Fatal(err)
		}
		if err := stream.CloseSend(); err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		for {
			frame, err := stream.Recv()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			var m struct {
				Chunk struct{ Data []byte }
			}
			if err := json.Unmarshal(frame.GetStreamJson(), &m); err != nil {
				t.Fatal(err)
			}
			said.Write(m.Chunk.Data)
		}
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("the page of the gone skill stays: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, "core/skills/own/SKILL.md")); err != nil {
			t.Errorf("the page of the own skill was not written: %v", err)
		}
		return dir, said.String()
	}

	_, text := run("")
	for _, want := range []string{"wrote core/skills/own/SKILL.md\n", "removed core/skills/gone/SKILL.md\n", " files in the corpus, "} {
		if !strings.Contains(text, want) {
			t.Errorf("the text form prints %q, not %q", text, want)
		}
	}
	_, printed := run("json")
	var got params.MarketplaceGenerated
	if err := json.Unmarshal([]byte(printed), &got); err != nil {
		t.Fatalf("the json form prints %q: %v", printed, err)
	}
	if got.Files == 0 || len(got.Written) == 0 || len(got.Removed) != 1 || got.Removed[0] != "core/skills/gone/SKILL.md" {
		t.Errorf("the json form prints %+v, want files > 0, written files and the removed page", got)
	}
}
