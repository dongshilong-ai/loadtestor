package generate

import (
	"fmt"

	"example.com/loadtest/internal/model"
)

// SelectTemplate deterministically picks a template from a mix for the given
// context. Selection is weighted by the mix items' normalized weights and is
// stable for the same (Seed, Shard, Index).
func SelectTemplate(m model.Mix, ctx Context) (string, error) {
	if len(m.Items) == 0 {
		return "", fmt.Errorf("mix %q has no items", m.ID)
	}

	var total float64
	for _, it := range m.Items {
		total += it.Weight
	}
	if total <= 0 {
		return "", fmt.Errorf("mix %q has non-positive total weight", m.ID)
	}

	u := newRNG(ctx, "template").Float64()
	cumulative := 0.0
	for i, w := range m.NormalizedWeights() {
		cumulative += w
		if u < cumulative {
			return m.Items[i].TemplateID, nil
		}
	}
	return m.Items[len(m.Items)-1].TemplateID, nil
}
