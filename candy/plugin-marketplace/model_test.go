package marketplace

import (
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestBuildModelRejectsFamilyWithNoContent is the reverse direction of the family contract:
// a declared family that publishes no skill and no agent is a dead registry entry, and the
// model fails closed naming it (opencharly/pod-charly-hooks#25).
func TestBuildModelRejectsFamilyWithNoContent(t *testing.T) {
	ks := &kindSet{
		Marketplace: &spec.Marketplace{Families: map[string]spec.MarketplaceFamily{
			"core": {},
			"dead": {},
		}},
		Skills: []spec.Skill{{Name: "one", Family: "core"}},
	}
	_, err := buildModel(ks)
	if err == nil || !strings.Contains(err.Error(), `marketplace family "dead" publishes no skill`) {
		t.Fatalf("want the empty-family error naming %q, got %v", "dead", err)
	}
}
