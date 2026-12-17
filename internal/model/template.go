package model

type MixItem struct {
	TemplateID string  `json:"template_id"`
	Weight     float64 `json:"weight"`
}

type Mix struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Items []MixItem `json:"items"`
}

func (m Mix) NormalizedWeights() []float64 {
	out := make([]float64, len(m.Items))
	var total float64
	for _, it := range m.Items {
		total += it.Weight
	}
	if total == 0 {
		return out
	}
	for i, it := range m.Items {
		out[i] = it.Weight / total
	}
	return out
}

type Template struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Body     string `json:"body"`
}

type Rule struct {
	ID         string         `json:"id"`
	TemplateID string         `json:"template_id"`
	Field      string         `json:"field"`
	Type       string         `json:"type"`
	Params     map[string]any `json:"params"`
}
