package model

import "testing"

func TestMixWeightNormalization(t *testing.T) {
	m := Mix{Items: []MixItem{{TemplateID: "a", Weight: 3}, {TemplateID: "b", Weight: 1}}}
	got := m.NormalizedWeights()
	if len(got) != 2 || got[0] != 0.75 || got[1] != 0.25 {
		t.Fatalf("unexpected weights: %v", got)
	}
}

func TestShardCalcs(t *testing.T) {
	s := Shard{StartIndex: 100, Count: 50}
	if s.EndIndex() != 150 {
		t.Fatalf("end=%d", s.EndIndex())
	}
}
