package marketplace

import (
	"fmt"
	"sort"

	"github.com/opencharly/spec/spec"
)

// model.go — the family aggregation. The marketplace entity's `families:` map declares every
// plugin family (the plugins/ directory name); each skill's `family:` field routes it into one.
// Both directions of the contract fail closed: a skill referencing an undeclared family is a
// HARD error (the marketplace entity is the single family registry, so a typo'd family cannot
// silently drop a skill), and a declared family that publishes no skill and no agent is a HARD
// error too (the map cannot carry a dead entry a retirement left behind).

// family is one marketplace plugin family: its declared metadata + the skills it owns.
type family struct {
	Name   string
	Meta   spec.MarketplaceFamily
	Skills []spec.Skill // sorted by name; agents (type: "agent") are emitted as agents/*.md
}

// buildModel aggregates the skill/hook entities into the family list, in deterministic order.
func buildModel(ks *kindSet) ([]family, error) {
	// Route every skill into its declared family FIRST (via pointers), then materialize the
	// family list — appending the struct value before routing would snapshot empty skill lists.
	byName := make(map[string]*family, len(ks.Marketplace.Families))
	for name, meta := range ks.Marketplace.Families {
		byName[name] = &family{Name: name, Meta: meta}
	}
	for _, s := range ks.Skills {
		f, ok := byName[s.Family]
		if !ok {
			return nil, fmt.Errorf("skill %q declares family %q which the marketplace entity does not declare (add it to the marketplace `families:` map)", s.Name, s.Family)
		}
		f.Skills = append(f.Skills, s)
	}
	// The reverse direction of the same contract: a declared family that publishes nothing is a
	// dead registry entry. Agents are skills of type "agent", so a family with zero skills has
	// no agent either. Fail closed, naming the family, so a retirement cannot leave an entry
	// nothing publishes.
	for _, f := range byName {
		if len(f.Skills) == 0 {
			return nil, fmt.Errorf("marketplace family %q publishes no skill and no agent (remove it from the `families:` map, or add its content)", f.Name)
		}
	}
	families := make([]family, 0, len(byName))
	for _, f := range byName {
		families = append(families, *f)
	}
	// Deterministic ordering: families by name, skills by name within a family.
	sort.Slice(families, func(i, j int) bool { return families[i].Name < families[j].Name })
	for i := range families {
		sort.Slice(families[i].Skills, func(a, b int) bool { return families[i].Skills[a].Name < families[i].Skills[b].Name })
	}
	return families, nil
}
