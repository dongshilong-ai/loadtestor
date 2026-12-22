package adapter

import (
	"fmt"
	"strings"

	"example.com/loadtest/internal/lme"
)

func validateLME(message string) error {
	if message == "" {
		return fmt.Errorf("lme: message is empty")
	}

	trimmed := strings.TrimSpace(message)
	if strings.HasPrefix(trimmed, "{") {
		// JSON templates (the native binary representation) are validated by
		// encoding them with a placeholder header.
		if rest := strings.TrimLeft(trimmed[1:], " \t\r\n"); strings.HasPrefix(rest, "\"") {
			return lme.ValidateJSON([]byte(trimmed))
		}
		return fmt.Errorf("lme: unresolved placeholder or brace in message")
	}
	if strings.ContainsAny(message, "{}") {
		return fmt.Errorf("lme: unresolved placeholder or brace in message")
	}

	if isHex(message) && len(message)%2 != 0 {
		return fmt.Errorf("lme: hex message has odd-length %d", len(message))
	}
	return nil
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
			continue
		}
		return false
	}
	return true
}
