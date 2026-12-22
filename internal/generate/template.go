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
	if isJSONTemplate(body) {
		return parseJSON(body), nil
	}
	return parseBinary(body)
}

// isJSONTemplate reports whether body is a JSON object template. Legacy binary
// templates may also start with '{' (a placeholder), so a JSON object must be
// followed by a quoted key.
func isJSONTemplate(body string) bool {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	rest := strings.TrimLeft(trimmed[1:], " \t\r\n")
	return strings.HasPrefix(rest, "\"")
}

// parseJSON extracts {identifier} placeholders from a JSON template while
// leaving the JSON object braces and any other braces as literal text.
func parseJSON(body string) []Token {
	var tokens []Token
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			tokens = append(tokens, Token{Text: text.String()})
			text.Reset()
		}
	}
	for i := 0; i < len(body); {
		if body[i] == '{' && i+1 < len(body) && isIdentStart(body[i+1]) {
			j := i + 1
			for j < len(body) && isIdentPart(body[j]) {
				j++
			}
			if j < len(body) && body[j] == '}' {
				flush()
				tokens = append(tokens, Token{Placeholder: body[i+1 : j]})
				i = j + 1
				continue
			}
		}
		text.WriteByte(body[i])
		i++
	}
	flush()
	return tokens
}

func isIdentStart(b byte) bool {
	return b == '_' || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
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
