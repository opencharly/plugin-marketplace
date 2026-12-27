package marketplace

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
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
