// Package marketplace serves the kind `marketplace` and the command `charly marketplace` (D-PLUG-1).
//
// Core calls NewServer in its own process for the copy its binary carries, and cmd/serve starts the
// same server as a process of its own (D-CORE-4, D-PROTO-3).
package marketplace

import (
	"context"
	"embed"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/opencharly/plugin-marketplace/params"
	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

//go:embed schema cue.mod
var schema embed.FS

type server struct {
	*sdk.Meta
	*sdk.KindRow
}

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	row := sdk.NewKindRow(schema, "schema", map[string]sdk.KindRules{"marketplace": rules})
	d := spec.DescribeOutput{Module: "github.com/opencharly/plugin-marketplace"}
	methods := row.Method()
	methods["marketplace"] = append(methods["marketplace"], "migrate")
	d.Method.Kind = methods
	d.Method.Subcommand = map[string][]spec.Word{"marketplace": {"run"}}
	return server{sdk.NewMeta(d), row}
}

// Run answers the `run` row of the command.
func (server) Run(stream pb.Charly_RunServer) error {
	return sdk.ServeCommandTable(stream, "marketplace", run)
}

// rules is D-VAL-28: each family of a marketplace installs as its own bundle.
func rules(_ context.Context, node spec.ValidateInput) ([]string, error) {
	var m params.Marketplace
	if err := decode(node.Body, &m); err != nil {
		return nil, err
	}
	families := map[spec.Name][]string{}
	for _, family := range slices.Sorted(maps.Keys(m.Family)) {
		bundle := m.Family[family].Bundle
		families[bundle] = append(families[bundle], family)
	}
	var broken []string
	for _, bundle := range slices.Sorted(maps.Keys(families)) {
		if shared := families[bundle]; len(shared) > 1 {
			broken = append(broken, fmt.Sprintf("the families %s all install as the bundle %q (D-VAL-28)", strings.Join(shared, ", "), bundle))
		}
	}
	return broken, nil
}
