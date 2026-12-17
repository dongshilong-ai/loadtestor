package adapter

import "fmt"

// Validator validates an encoded protocol message.
//
// TODO: replace DefaultValidator with the in-house FIX/LME encoder for authoritative validation.
type Validator interface {
	Validate(protocol, message string) error
}

// DefaultValidator performs lightweight structural validation for supported
// protocols. It does not encode or decode proprietary wire formats.
type DefaultValidator struct{}

// Validate dispatches to the structural validator for the given protocol.
func (DefaultValidator) Validate(protocol, message string) error {
	switch protocol {
	case "fix":
		return validateFIX(message)
	case "lme":
		return validateLME(message)
	default:
		return fmt.Errorf("unsupported protocol %q", protocol)
	}
}

// Validate runs the default validator.
func Validate(protocol, message string) error {
	return DefaultValidator{}.Validate(protocol, message)
}
