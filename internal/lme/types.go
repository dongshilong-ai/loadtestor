// Package lme implements the LME Order Entry Gateway binary protocol
// (Binary Order Entry Specification v1.9.4).
//
// The package provides a schema-driven encoder for the messages used by the
// load generator plus a small TCP session that performs logon/logout and
// tracks sequence numbers. Field values are supplied as a map keyed by the
// specification's field names (for example "ClientOrderID", "SecurityID").
package lme

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Message types defined by the specification.
const (
	MsgHeartbeat             uint8 = 0
	MsgTestRequest           uint8 = 1
	MsgResendRequest         uint8 = 2
	MsgReject                uint8 = 3
	MsgSequenceReset         uint8 = 4
	MsgLogon                 uint8 = 5
	MsgLogout                uint8 = 6
	MsgBusinessMessageReject uint8 = 7
	MsgExecutionReport       uint8 = 8
	MsgNewOrder              uint8 = 12
	MsgAmendOrder            uint8 = 13
	MsgCancelOrder           uint8 = 15
	MsgMassQuote             uint8 = 22
)

// ErrDisconnected reports that the TCP connection is no longer usable.
var ErrDisconnected = errors.New("lme: disconnected")

// Header is the fixed 53-byte message header.
type Header struct {
	MsgType         uint8
	SeqNum          uint32
	CompID          string
	SendingTime     time.Time
	PossDup         bool
	PossResend      bool
	OrigSendingTime time.Time
}

type fieldType int

const (
	typeChar fieldType = iota
	typeString
	typeUInt8
	typeInt8
	typeUInt16
	typeInt16
	typeUInt32
	typeInt32
	typeUInt64
	typeInt64
	typePrice
	typeTimestamp
	typeQuoteSets
)

type fieldSpec struct {
	BP       int
	Name     string
	Type     fieldType
	Size     int
	Required bool
}

type schema struct {
	fields []fieldSpec
	byName map[string]fieldSpec
}

func newSchema(fields ...fieldSpec) *schema {
	s := &schema{fields: fields, byName: make(map[string]fieldSpec, len(fields))}
	for _, f := range fields {
		s.byName[f.Name] = f
	}
	return s
}

// messageTypeFromValue resolves a message type from a JSON value. Numeric
// values and numeric strings are accepted, as are names such as "NewOrder",
// "new order" and "NewOrderSingle".
func messageTypeFromValue(v any) (uint8, error) {
	switch n := v.(type) {
	case json.Number:
		u, err := strconv.ParseUint(n.String(), 10, 8)
		if err != nil {
			return 0, fmt.Errorf("lme: invalid message type %q", n.String())
		}
		return uint8(u), nil
	case string:
		trimmed := strings.TrimSpace(n)
		if u, err := strconv.ParseUint(trimmed, 10, 8); err == nil {
			return uint8(u), nil
		}
		if mt, ok := messageTypeNames[normalizeName(trimmed)]; ok {
			return mt, nil
		}
		return 0, fmt.Errorf("lme: unknown message type %q", n)
	case float64:
		if n < 0 || n > 255 || n != float64(uint8(n)) {
			return 0, fmt.Errorf("lme: invalid message type %v", n)
		}
		return uint8(n), nil
	case int:
		if n < 0 || n > 255 {
			return 0, fmt.Errorf("lme: invalid message type %v", n)
		}
		return uint8(n), nil
	default:
		return 0, fmt.Errorf("lme: message type is required")
	}
}

func normalizeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var messageTypeNames = map[string]uint8{
	"heartbeat":             MsgHeartbeat,
	"testrequest":           MsgTestRequest,
	"resendrequest":         MsgResendRequest,
	"reject":                MsgReject,
	"sequencereset":         MsgSequenceReset,
	"logon":                 MsgLogon,
	"logout":                MsgLogout,
	"businessmessagereject": MsgBusinessMessageReject,
	"businessreject":        MsgBusinessMessageReject,
	"executionreport":       MsgExecutionReport,
	"neworder":              MsgNewOrder,
	"newordersingle":        MsgNewOrder,
	"amend":                 MsgAmendOrder,
	"amendorder":            MsgAmendOrder,
	"ordercancelreplace":    MsgAmendOrder,
	"cancel":                MsgCancelOrder,
	"cancelorder":           MsgCancelOrder,
	"ordercancelrequest":    MsgCancelOrder,
	"massquote":             MsgMassQuote,
}
