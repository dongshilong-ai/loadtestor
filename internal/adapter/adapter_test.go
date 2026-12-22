package adapter

import (
	"strings"
	"testing"
)

var _ Validator = DefaultValidator{}

func TestValidateFIXValid(t *testing.T) {
	messages := []string{
		"35=D\x0111=O1\x0155=ALI",
		"35=D\x0111=O1\x0155=ALI\x01",
		"35=D\x0111=O1\x0155=ALI\x0158=note=with=equals",
		"35=D",
	}
	for _, message := range messages {
		if err := Validate("fix", message); err != nil {
			t.Errorf("Validate(fix, %q) = %v, want nil", message, err)
		}
	}
}

func TestValidateFIXAllowsSingleTrailingSOH(t *testing.T) {
	if err := Validate("fix", "35=D\x0111=O1\x01"); err != nil {
		t.Fatalf("Validate(fix, single trailing SOH) = %v, want nil", err)
	}
}

func TestValidateLMEValid(t *testing.T) {
	messages := []string{
		"01020A",
		"deadBEEF",
		"ORD11",
		"order-11",
	}
	for _, message := range messages {
		if err := Validate("lme", message); err != nil {
			t.Errorf("Validate(lme, %q) = %v, want nil", message, err)
		}
	}
}

func TestValidateLMEJSON(t *testing.T) {
	valid := []string{
		`{"MsgType":6,"SessionStatus":4}`,
		`{"MsgType":"Logout"}`,
		`{"MsgType":"TestRequest","TestRequestID":"T1"}`,
	}
	for _, message := range valid {
		if err := Validate("lme", message); err != nil {
			t.Errorf("Validate(lme, %q) = %v, want nil", message, err)
		}
	}
}

func TestValidateLMEJSONErrors(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    string
	}{
		{"missing MsgType", `{"SessionStatus":4}`, "MsgType"},
		{"missing required field", `{"MsgType":12}`, "ClientOrderID"},
		{"unknown field", `{"MsgType":6,"Bogus":1}`, "Bogus"},
		{"malformed", `{"MsgType":}`, "decode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate("lme", tt.message)
			if err == nil {
				t.Fatalf("Validate(lme, %q) = nil, want error", tt.message)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate(lme, %q) = %q, want error containing %q", tt.message, err, tt.want)
			}
		})
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		message  string
		want     string
	}{
		{"fix empty", "fix", "", "empty"},
		{"fix missing MsgType", "fix", "11=O1\x0155=ALI", "MsgType"},
		{"fix leading empty field", "fix", "\x0135=D", "empty field"},
		{"fix interior empty field", "fix", "35=D\x01\x0111=O1", "empty field"},
		{"fix multiple trailing empty fields", "fix", "35=D\x01\x01\x01", "empty field"},
		{"fix malformed field", "fix", "35=D\x01BAD", "missing '='"},
		{"fix non-numeric tag", "fix", "35=D\x01X1=O1", "invalid tag"},
		{"fix zero tag", "fix", "35=D\x010=O1", "invalid tag"},
		{"fix empty value", "fix", "35=D\x0111=", "empty value"},
		{"fix leftover placeholder", "fix", "35=D\x0111={X}", "placeholder"},
		{"fix leftover closing brace", "fix", "35=D\x0111=X}", "placeholder"},
		{"lme empty", "lme", "", "empty"},
		{"lme odd-length hex", "lme", "010", "odd-length"},
		{"lme leftover placeholder", "lme", "{X}", "placeholder"},
		{"lme leftover closing brace", "lme", "X}", "placeholder"},
		{"unknown protocol", "json", "{}", `unsupported protocol "json"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.protocol, tt.message)
			if err == nil {
				t.Fatalf("Validate(%q, %q) = nil, want error", tt.protocol, tt.message)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate(%q, %q) = %q, want error containing %q", tt.protocol, tt.message, err, tt.want)
			}
		})
	}
}

func TestUnknownProtocolCheckedBeforeMessage(t *testing.T) {
	err := Validate("bogus", "")
	if err == nil || err.Error() != `unsupported protocol "bogus"` {
		t.Fatalf("Validate(bogus, \"\") = %v, want unsupported protocol error", err)
	}
}
