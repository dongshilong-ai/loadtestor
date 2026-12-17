package generate

import (
	"fmt"
	"strings"
)

type Token struct {
	Text        string
	Placeholder string
}

const soh = "\x01"

func ParseTemplate(body string) ([]Token, error) {
	if strings.Contains(body, soh) {
		return parseFixed(body)
	}
	return parseBinary(body)
}

func parseFixed(body string) ([]Token, error) {
	fields := strings.Split(body, soh)
	tokens := make([]Token, 0, len(fields))

	for i, field := range fields {
		prefix := ""
		if i > 0 {
			prefix = soh
		}

		open := strings.IndexByte(field, '{')
		close := strings.IndexByte(field, '}')
		if open < 0 && close < 0 {
			tokens = append(tokens, Token{Text: prefix + field})
			continue
		}
		if open < 0 || close < 0 || close < open {
			return nil, fmt.Errorf("template: unmatched brace in field %q", field)
		}

		name := field[open+1 : close]
		if name == "" || strings.ContainsAny(name, "{}") {
			return nil, fmt.Errorf("template: invalid placeholder in field %q", field)
		}

		suffix := field[close+1:]
		if strings.ContainsAny(suffix, "{}") {
			return nil, fmt.Errorf("template: multiple or unmatched placeholders in field %q", field)
		}

		tokens = append(tokens, Token{Text: prefix + field[:open], Placeholder: name})
		if suffix != "" {
			tokens = append(tokens, Token{Text: suffix})
		}
	}

	return tokens, nil
}

func parseBinary(body string) ([]Token, error) {
	var tokens []Token

	for body != "" {
		open := strings.IndexByte(body, '{')
		if open < 0 {
			if strings.IndexByte(body, '}') >= 0 {
				return nil, fmt.Errorf("template: unmatched brace in %q", body)
			}
			tokens = append(tokens, Token{Text: body})
			break
		}

		if strings.IndexByte(body[:open], '}') >= 0 {
			return nil, fmt.Errorf("template: unmatched brace in %q", body)
		}
		if open > 0 {
			tokens = append(tokens, Token{Text: body[:open]})
		}

		rest := body[open+1:]
		close := strings.IndexByte(rest, '}')
		if close < 0 {
			return nil, fmt.Errorf("template: unmatched brace in %q", body)
		}

		name := rest[:close]
		if name == "" || strings.ContainsAny(name, "{}") {
			return nil, fmt.Errorf("template: invalid placeholder in %q", body)
		}

		tokens = append(tokens, Token{Placeholder: name})
		body = rest[close+1:]
	}

	return tokens, nil
}
