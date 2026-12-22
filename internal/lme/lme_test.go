package lme

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"
	"time"
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

func testNow() time.Time {
	return time.Date(2026, 12, 21, 12, 0, 0, 123456000, time.UTC)
}

func crcOf(frame []byte) uint32 {
	return crc32.Checksum(frame[:len(frame)-4], castagnoli)
}

func TestEncodeLogoutFrame(t *testing.T) {
	now := testNow()
	frame, err := Encode(Header{
		MsgType:     MsgLogout,
		SeqNum:      7,
		CompID:      "LOADTEST",
		SendingTime: now,
	}, map[string]any{"SessionStatus": 4})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	if len(frame) != 58 {
		t.Fatalf("frame length = %d, want 58 (%x)", len(frame), frame)
	}
	if frame[0] != 0x02 {
		t.Fatalf("STX = %#x, want 0x02", frame[0])
	}
	if got := binary.LittleEndian.Uint16(frame[1:3]); int(got) != len(frame) {
		t.Fatalf("length field = %d, want %d", got, len(frame))
	}
	if frame[3] != MsgLogout {
		t.Fatalf("msg type = %d, want %d", frame[3], MsgLogout)
	}
	if got := binary.LittleEndian.Uint32(frame[4:8]); got != 7 {
		t.Fatalf("seq = %d, want 7", got)
	}
	if frame[8] != 0 || frame[9] != 0 {
		t.Fatalf("PossDup/PossResend = %d/%d, want 0/0", frame[8], frame[9])
	}
	if got := strings.TrimRight(string(frame[10:21]), "\x00"); got != "LOADTEST" {
		t.Fatalf("CompID = %q, want LOADTEST", got)
	}
	if got := binary.LittleEndian.Uint64(frame[21:29]); got != uint64(now.UnixNano()/1000*1000) {
		t.Fatalf("SendingTime = %d, want %d", got, now.UnixNano()/1000*1000)
	}
	if got := binary.LittleEndian.Uint64(frame[29:37]); got != 0 {
		t.Fatalf("OrigSendingTime = %d, want 0", got)
	}
	// Presence map BP0 (SessionStatus) is the most significant bit of byte 0.
	if frame[37] != 0x80 {
		t.Fatalf("presence map byte0 = %#x, want 0x80", frame[37])
	}
	for i := 38; i < 53; i++ {
		if frame[i] != 0 {
			t.Fatalf("presence map byte %d = %#x, want 0", i-37, frame[i])
		}
	}
	if frame[53] != 4 {
		t.Fatalf("SessionStatus byte = %d, want 4", frame[53])
	}
	if got, want := binary.LittleEndian.Uint32(frame[54:58]), crcOf(frame); got != want {
		t.Fatalf("checksum = %#x, want %#x", got, want)
	}
}

func TestEncodeNewOrderFrame(t *testing.T) {
	now := testNow()
	values := map[string]any{
		"ClientOrderID":                "ORD1",
		"SecurityID":                   uint64(1001),
		"Side":                         1,
		"OrderQuantity":                10,
		"OrderType":                    2,
		"OrderPrice":                   123.456789,
		"TimeInForce":                  0,
		"OrderRestrictions":            "D",
		"OrderCapacity":                "P",
		"AccountType":                  3,
		"OriginationTrader":            "T1",
		"InvestmentDecisionWithinFirm": uint64(1),
		"ExecutionWithinFirm":          uint64(1),
		"BrokerClientID":               "B1",
	}
	frame, err := Encode(Header{MsgType: MsgNewOrder, SeqNum: 2, CompID: "LOADTEST", SendingTime: now}, values)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	// Header 53 + body 127 + checksum 4.
	if len(frame) != 184 {
		t.Fatalf("frame length = %d, want 184 (%x)", len(frame), frame)
	}
	if got := binary.LittleEndian.Uint16(frame[1:3]); int(got) != len(frame) {
		t.Fatalf("length field = %d, want %d", got, len(frame))
	}
	if frame[3] != MsgNewOrder {
		t.Fatalf("msg type = %d, want %d", frame[3], MsgNewOrder)
	}

	// Presence map bits: 0,4,5,6,7 | 8,9,10,11,12,13 | 19 | 25,26,30.
	wantPM := []byte{0x8F, 0xFC, 0x10, 0x62, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(frame[37:53], wantPM) {
		t.Fatalf("presence map = % x, want % x", frame[37:53], wantPM)
	}

	body := frame[53 : len(frame)-4]
	if got := strings.TrimRight(string(body[0:19]), "\x00"); got != "ORD1" {
		t.Fatalf("ClientOrderID = %q, want ORD1", got)
	}
	if got := binary.LittleEndian.Uint64(body[19:27]); got != 1001 {
		t.Fatalf("SecurityID = %d, want 1001", got)
	}
	if got := binary.LittleEndian.Uint64(body[27:35]); got != uint64(now.UnixNano()/1000*1000) {
		t.Fatalf("TransactTime = %d, want %d", got, now.UnixNano()/1000*1000)
	}
	if body[35] != 1 {
		t.Fatalf("Side = %d, want 1", body[35])
	}
	if got := int32(binary.LittleEndian.Uint32(body[36:40])); got != 10 {
		t.Fatalf("OrderQuantity = %d, want 10", got)
	}
	if body[40] != 2 {
		t.Fatalf("OrderType = %d, want 2", body[40])
	}
	if got := int64(binary.LittleEndian.Uint64(body[41:49])); got != 123456789 {
		t.Fatalf("OrderPrice = %d, want 123456789", got)
	}
	if got, want := binary.LittleEndian.Uint32(frame[len(frame)-4:]), crcOf(frame); got != want {
		t.Fatalf("checksum = %#x, want %#x", got, want)
	}
}

func TestEncodeRequiresMandatoryField(t *testing.T) {
	_, err := Encode(Header{MsgType: MsgNewOrder, SeqNum: 1, CompID: "LOADTEST"}, map[string]any{
		"SecurityID": 1001,
	})
	if err == nil || !strings.Contains(err.Error(), "ClientOrderID") {
		t.Fatalf("Encode error = %v, want missing ClientOrderID", err)
	}
}

func TestEncodeRejectsOverlongString(t *testing.T) {
	_, err := Encode(Header{MsgType: MsgLogout, SeqNum: 1, CompID: "LOADTEST"}, map[string]any{
		"SessionStatus": 4,
	})
	if err != nil {
		t.Fatalf("baseline Encode: %v", err)
	}
	_, err = Encode(Header{MsgType: MsgLogon, SeqNum: 1, CompID: strings.Repeat("X", 11)}, map[string]any{
		"NextExpectedMsgSeqNum": 1,
		"HeartbeatInterval":     30,
	})
	if err == nil || !strings.Contains(err.Error(), "CompID") {
		t.Fatalf("Encode error = %v, want overlong CompID", err)
	}
}

func TestEncodeRejectsUnknownField(t *testing.T) {
	_, err := Encode(Header{MsgType: MsgLogout, SeqNum: 1, CompID: "LOADTEST"}, map[string]any{
		"SessionStatus": 4,
		"Bogus":         1,
	})
	if err == nil || !strings.Contains(err.Error(), "Bogus") {
		t.Fatalf("Encode error = %v, want unknown field Bogus", err)
	}
}

func TestDecodeValues(t *testing.T) {
	mt, values, err := DecodeValues([]byte(`{"MsgType":"NewOrder","ClientOrderID":"ORD1","SecurityID":1001,"OrderPrice":123.45}`))
	if err != nil {
		t.Fatalf("DecodeValues: %v", err)
	}
	if mt != MsgNewOrder {
		t.Fatalf("msg type = %d, want %d", mt, MsgNewOrder)
	}
	if values["ClientOrderID"] != "ORD1" {
		t.Fatalf("ClientOrderID = %v, want ORD1", values["ClientOrderID"])
	}
	if _, ok := values["MsgType"]; ok {
		t.Fatalf("MsgType should be removed from values")
	}
}

func TestEncodeJSON(t *testing.T) {
	frame, err := EncodeJSON([]byte(`{"MsgType":6,"SessionStatus":4}`), Header{SeqNum: 1, CompID: "LOADTEST", SendingTime: testNow()})
	if err != nil {
		t.Fatalf("EncodeJSON: %v", err)
	}
	if frame[3] != MsgLogout {
		t.Fatalf("msg type = %d, want %d", frame[3], MsgLogout)
	}
}

func TestValidateFrameDetectsCorruption(t *testing.T) {
	frame, err := Encode(Header{MsgType: MsgLogout, SeqNum: 1, CompID: "LOADTEST", SendingTime: testNow()}, map[string]any{"SessionStatus": 4})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if err := ValidateFrame(frame); err != nil {
		t.Fatalf("ValidateFrame(valid) = %v", err)
	}
	frame[53] ^= 0xFF
	if err := ValidateFrame(frame); err == nil {
		t.Fatalf("ValidateFrame(corrupt) = nil, want checksum error")
	}
}

func TestDecodeHeader(t *testing.T) {
	frame, err := Encode(Header{MsgType: MsgLogout, SeqNum: 9, CompID: "LOADTEST", SendingTime: testNow()}, map[string]any{"SessionStatus": 4})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	h, err := DecodeHeader(frame)
	if err != nil {
		t.Fatalf("DecodeHeader: %v", err)
	}
	if h.MsgType != MsgLogout || h.SeqNum != 9 || h.CompID != "LOADTEST" {
		t.Fatalf("header = %+v, want logout seq 9 LOADTEST", h)
	}
}

func TestEncodeMassQuoteFrame(t *testing.T) {
	now := testNow()
	values := map[string]any{
		"QuoteID":                     "Q1",
		"AccountType":                 3,
		"OrderRestrictions":           "D",
		"OrderCapacity":               "P",
		"OriginationTrader":           "T1",
		"ExecutionDecisionWithinFirm": uint64(1),
		"BrokerClientID":              "B1",
		"QuoteSets": []any{
			map[string]any{
				"SecurityID": uint64(1001),
				"QuoteEntries": []any{
					map[string]any{
						"QuoteEntryID":    1,
						"QuotePriceLevel": 1,
						"BidSize":         10,
						"OfferSize":       10,
						"BidPrice":        100.5,
						"OfferPrice":      101.5,
					},
				},
			},
		},
	}
	frame, err := Encode(Header{MsgType: MsgMassQuote, SeqNum: 1, CompID: "LOADTEST", SendingTime: now}, values)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if got := binary.LittleEndian.Uint16(frame[1:3]); int(got) != len(frame) {
		t.Fatalf("length field = %d, want %d", got, len(frame))
	}
	if frame[3] != MsgMassQuote {
		t.Fatalf("msg type = %d, want %d", frame[3], MsgMassQuote)
	}
	wantPM := []byte{0xF8, 0x20, 0x44, 0xC0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	if !bytes.Equal(frame[37:53], wantPM) {
		t.Fatalf("presence map = % x, want % x", frame[37:53], wantPM)
	}
	body := frame[53 : len(frame)-4]
	quoteSetMapOffset := 19 + 8 + 1 + 1 + 1 + 41 + 8 + 17 + 1 + 1
	if body[quoteSetMapOffset] != 0x60 {
		t.Fatalf("quote set presence map = %#x, want 0x60", body[quoteSetMapOffset])
	}
	entrySetMapOffset := quoteSetMapOffset + 1 + 8 + 1
	if body[entrySetMapOffset] != 0xFC {
		t.Fatalf("quote entry presence map = %#x, want 0xFC", body[entrySetMapOffset])
	}
	if got, want := binary.LittleEndian.Uint32(frame[len(frame)-4:]), crcOf(frame); got != want {
		t.Fatalf("checksum = %#x, want %#x", got, want)
	}
}
