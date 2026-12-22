package generate

import (
	"fmt"
	"strings"

	"example.com/loadtest/internal/model"
)

// Render expands a template body by replacing each placeholder with the value
// produced by its matching rule. Literal token text (including FIX SOH
// separators) is preserved verbatim.
func Render(t model.Template, rules map[string]model.Rule, ctx Context, catalog Catalog) (string, error) {
	tokens, err := ParseTemplate(t.Body)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	for _, tok := range tokens {
		b.WriteString(tok.Text)
		if tok.Placeholder == "" {
			continue
		}

		rule, ok := rules[tok.Placeholder]
		if !ok {
			return "", fmt.Errorf("unmatched placeholder %q", tok.Placeholder)
		}
		if rule.Field == "" {
			rule.Field = tok.Placeholder
		}
		value := ApplyRule(rule, ctx, catalog)
		if err, ok := value.(error); ok {
			return "", err
		}
		if value == nil {
			return "", fmt.Errorf("placeholder %q produced no value", tok.Placeholder)
		}
		b.WriteString(fmt.Sprint(value))
	}
	return b.String(), nil
}
