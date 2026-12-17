package adapter

import (
	"fmt"
	"strconv"
	"strings"
)

const soh = "\x01"

func validateFIX(message string) error {
	if message == "" {
		return fmt.Errorf("fix: message is empty")
	}
	if strings.ContainsAny(message, "{}") {
		return fmt.Errorf("fix: unresolved placeholder or brace in message")
	}

	fields := strings.Split(message, soh)
	if len(fields) > 0 && fields[len(fields)-1] == "" {
		fields = fields[:len(fields)-1]
	}

	hasMsgType := false
	for i, field := range fields {
		if field == "" {
			return fmt.Errorf("fix: empty field at position %d", i+1)
		}

		tagText, value, ok := strings.Cut(field, "=")
		if !ok {
			return fmt.Errorf("fix: field %q missing '='", field)
		}

		tag, err := strconv.Atoi(tagText)
		if err != nil || tag < 1 || !isDigits(tagText) {
			return fmt.Errorf("fix: field %q has invalid tag %q", field, tagText)
		}
		if value == "" {
			return fmt.Errorf("fix: field %q has empty value", field)
		}
		if tag == 35 {
			hasMsgType = true
		}
	}

	if !hasMsgType {
		return fmt.Errorf("fix: missing MsgType field (35)")
	}
	return nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
