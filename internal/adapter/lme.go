package adapter

import (
	"fmt"
	"strings"
)

func validateLME(message string) error {
	if message == "" {
		return fmt.Errorf("lme: message is empty")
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
