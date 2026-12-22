package lme

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	stx           = 0x02
	headerLen     = 53
	presenceLen   = 16
	checksumLen   = 4
	maxMessageLen = 65534
)

var castagnoliTable = crc32.MakeTable(crc32.Castagnoli)

// Encode builds a complete wire frame (header, body, checksum) for the given
// message type. Field values are keyed by their specification names. Required
// timestamps (TransactTime) are filled from the header when omitted.
func Encode(h Header, values map[string]any) ([]byte, error) {
	sch, ok := schemas[h.MsgType]
	if !ok {
		return nil, fmt.Errorf("lme: unsupported message type %d", h.MsgType)
	}
	if h.CompID == "" {
		return nil, fmt.Errorf("lme: CompID is required")
	}
	if len(h.CompID) >= 11 {
		return nil, fmt.Errorf("lme: CompID %q is too long (max 10 bytes)", h.CompID)
	}
	if h.SendingTime.IsZero() {
		h.SendingTime = time.Now()
	}

	vals, err := prepareValues(h, sch, values)
	if err != nil {
		return nil, err
	}
	for k := range vals {
		if k == "MsgType" || k == "MessageType" {
			continue
		}
		if _, ok := sch.byName[k]; !ok {
			return nil, fmt.Errorf("lme: unknown field %q for message type %d", k, h.MsgType)
		}
	}

	var body bytes.Buffer
	presence := make([]byte, presenceLen)
	for _, f := range sch.fields {
		v, present := vals[f.Name]
		if !present || v == nil {
			if f.Required {
				return nil, fmt.Errorf("lme: missing required field %q", f.Name)
			}
			continue
		}
		setBit(presence, f.BP)
		if f.Type == typeQuoteSets {
			sets, ok := v.([]quoteSet)
			if !ok {
				return nil, fmt.Errorf("lme: field %s has invalid type %T", f.Name, v)
			}
			if err := encodeQuoteSets(&body, sets); err != nil {
				return nil, fmt.Errorf("lme: field %s: %w", f.Name, err)
			}
			continue
		}
		if err := encodeField(&body, f, v); err != nil {
			return nil, fmt.Errorf("lme: field %s: %w", f.Name, err)
		}
	}

	total := headerLen + body.Len() + checksumLen
	if total > maxMessageLen {
		return nil, fmt.Errorf("lme: message length %d exceeds %d", total, maxMessageLen)
	}

	frame := make([]byte, 0, total)
	frame = append(frame, stx)
	frame = binary.LittleEndian.AppendUint16(frame, uint16(total))
	frame = append(frame, h.MsgType)
	frame = binary.LittleEndian.AppendUint32(frame, h.SeqNum)
	frame = append(frame, boolByte(h.PossDup), boolByte(h.PossResend))
	frame, err = appendStringN(frame, h.CompID, 11)
	if err != nil {
		return nil, fmt.Errorf("lme: CompID: %w", err)
	}
	frame = binary.LittleEndian.AppendUint64(frame, timestampValue(h.SendingTime))
	orig := h.OrigSendingTime
	if h.PossDup && orig.IsZero() {
		orig = h.SendingTime
	}
	frame = binary.LittleEndian.AppendUint64(frame, timestampValue(orig))
	frame = append(frame, presence...)
	frame = append(frame, body.Bytes()...)

	sum := crc32.Checksum(frame, castagnoliTable)
	frame = binary.LittleEndian.AppendUint32(frame, sum)
	return frame, nil
}

// EncodeJSON decodes a JSON field map (including a "MsgType" member) and
// encodes it into a frame.
func EncodeJSON(data []byte, h Header) ([]byte, error) {
	mt, vals, err := DecodeValues(data)
	if err != nil {
		return nil, err
	}
	h.MsgType = mt
	return Encode(h, vals)
}

// ValidateJSON checks that a JSON field map is complete enough to encode. It
// does not require a real CompID or sequence number.
func ValidateJSON(data []byte) error {
	mt, vals, err := DecodeValues(data)
	if err != nil {
		return err
	}
	_, err = Encode(Header{MsgType: mt, SeqNum: 1, CompID: "VALIDATE", SendingTime: time.Unix(0, 0)}, vals)
	return err
}

// DecodeValues parses a JSON field map and removes the message type member.
func DecodeValues(data []byte) (uint8, map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return 0, nil, fmt.Errorf("lme: decode message: %w", err)
	}
	mtVal, ok := raw["MsgType"]
	if !ok {
		mtVal, ok = raw["MessageType"]
	}
	if !ok {
		return 0, nil, fmt.Errorf("lme: MsgType is required")
	}
	mt, err := messageTypeFromValue(mtVal)
	if err != nil {
		return 0, nil, err
	}
	delete(raw, "MsgType")
	delete(raw, "MessageType")
	return mt, raw, nil
}

// DecodeHeader parses the fixed header of a wire frame.
func DecodeHeader(frame []byte) (Header, error) {
	if len(frame) < headerLen+checksumLen {
		return Header{}, fmt.Errorf("lme: frame too short (%d bytes)", len(frame))
	}
	if frame[0] != stx {
		return Header{}, fmt.Errorf("lme: invalid start of message %#x", frame[0])
	}
	length := int(binary.LittleEndian.Uint16(frame[1:3]))
	if length != len(frame) {
		return Header{}, fmt.Errorf("lme: length field %d does not match frame %d", length, len(frame))
	}
	return Header{
		MsgType:         frame[3],
		SeqNum:          binary.LittleEndian.Uint32(frame[4:8]),
		PossDup:         frame[8] != 0,
		PossResend:      frame[9] != 0,
		CompID:          strings.TrimRight(string(frame[10:21]), "\x00"),
		SendingTime:     time.Unix(0, int64(binary.LittleEndian.Uint64(frame[21:29]))),
		OrigSendingTime: time.Unix(0, int64(binary.LittleEndian.Uint64(frame[29:37]))),
	}, nil
}

// ValidateFrame checks the start byte, length and CRC32C checksum.
func ValidateFrame(frame []byte) error {
	if len(frame) < headerLen+checksumLen {
		return fmt.Errorf("lme: frame too short (%d bytes)", len(frame))
	}
	if frame[0] != stx {
		return fmt.Errorf("lme: invalid start of message %#x", frame[0])
	}
	length := int(binary.LittleEndian.Uint16(frame[1:3]))
	if length != len(frame) {
		return fmt.Errorf("lme: length field %d does not match frame %d", length, len(frame))
	}
	got := binary.LittleEndian.Uint32(frame[len(frame)-checksumLen:])
	want := crc32.Checksum(frame[:len(frame)-checksumLen], castagnoliTable)
	if got != want {
		return fmt.Errorf("lme: checksum mismatch: got %#x want %#x", got, want)
	}
	return nil
}

func prepareValues(h Header, sch *schema, values map[string]any) (map[string]any, error) {
	vals := make(map[string]any, len(values)+2)
	for k, v := range values {
		vals[k] = v
	}
	if _, ok := sch.byName["TransactTime"]; ok {
		if _, present := vals["TransactTime"]; !present {
			vals["TransactTime"] = h.SendingTime
		}
	}
	if h.MsgType == MsgMassQuote {
		delete(vals, "NoQuoteSets")
		sets, err := parseQuoteSets(vals["QuoteSets"])
		if err != nil {
			return nil, err
		}
		total := 0
		for _, s := range sets {
			total += len(s.entries)
		}
		if total < 1 || total > 20 {
			return nil, fmt.Errorf("lme: TotalQuoteEntries must be 1..20, got %d", total)
		}
		if len(sets) < 1 || len(sets) > total {
			return nil, fmt.Errorf("lme: NoQuoteSets must be 1..%d, got %d", total, len(sets))
		}
		if v, ok := vals["TotalQuoteEntries"]; ok {
			n, err := toUint8(v)
			if err != nil {
				return nil, fmt.Errorf("lme: field TotalQuoteEntries: %w", err)
			}
			if int(n) != total {
				return nil, fmt.Errorf("lme: TotalQuoteEntries=%d but quote sets contain %d entries", n, total)
			}
		} else {
			vals["TotalQuoteEntries"] = total
		}
		vals["QuoteSets"] = sets
	}
	return vals, nil
}

type quoteSet struct {
	securityID any
	entries    []map[string]any
}

func parseQuoteSets(v any) ([]quoteSet, error) {
	rawSets, ok := asSlice(v)
	if !ok {
		return nil, fmt.Errorf("lme: QuoteSets must be a list, got %T", v)
	}
	if len(rawSets) == 0 {
		return nil, fmt.Errorf("lme: QuoteSets must not be empty")
	}
	sets := make([]quoteSet, 0, len(rawSets))
	for i, raw := range rawSets {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("lme: QuoteSets[%d] must be an object, got %T", i, raw)
		}
		sec, ok := m["SecurityID"]
		if !ok || sec == nil {
			return nil, fmt.Errorf("lme: QuoteSets[%d].SecurityID is required", i)
		}
		rawEntries, ok := asSlice(m["QuoteEntries"])
		if !ok {
			return nil, fmt.Errorf("lme: QuoteSets[%d].QuoteEntries must be a list", i)
		}
		if len(rawEntries) < 1 || len(rawEntries) > 3 {
			return nil, fmt.Errorf("lme: QuoteSets[%d].QuoteEntries must contain 1..3 entries", i)
		}
		entries := make([]map[string]any, 0, len(rawEntries))
		for j, rawEntry := range rawEntries {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("lme: QuoteSets[%d].QuoteEntries[%d] must be an object", i, j)
			}
			entries = append(entries, entry)
		}
		sets = append(sets, quoteSet{securityID: sec, entries: entries})
	}
	return sets, nil
}

func asSlice(v any) ([]any, bool) {
	switch s := v.(type) {
	case []any:
		return s, true
	case []map[string]any:
		out := make([]any, len(s))
		for i := range s {
			out[i] = s[i]
		}
		return out, true
	default:
		return nil, false
	}
}

func encodeQuoteSets(b *bytes.Buffer, sets []quoteSet) error {
	b.WriteByte(byte(len(sets)))
	for i, qs := range sets {
		// Quote Sets Field Presence Map (1 byte): BP1 SecurityID, BP2 No Quote Entries.
		b.WriteByte(0x60)
		sec, err := toUint64(qs.securityID)
		if err != nil {
			return fmt.Errorf("QuoteSets[%d].SecurityID: %w", i, err)
		}
		if sec == math.MaxUint64 {
			return fmt.Errorf("QuoteSets[%d].SecurityID is the null value", i)
		}
		b.Write(binary.LittleEndian.AppendUint64(nil, sec))
		b.WriteByte(byte(len(qs.entries)))
		for j, e := range qs.entries {
			// Quote Entry Field Presence Map (1 byte): BP0..BP5.
			b.WriteByte(0xFC)
			id := any(j + 1)
			if v, ok := e["QuoteEntryID"]; ok {
				id = v
			}
			n, err := toUint8(id)
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].QuoteEntryID: %w", i, j, err)
			}
			b.WriteByte(n)
			n, err = toUint8(e["QuotePriceLevel"])
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].QuotePriceLevel: %w", i, j, err)
			}
			b.WriteByte(n)
			bidSize, err := toInt32(e["BidSize"])
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].BidSize: %w", i, j, err)
			}
			b.Write(binary.LittleEndian.AppendUint32(nil, uint32(bidSize)))
			offerSize, err := toInt32(e["OfferSize"])
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].OfferSize: %w", i, j, err)
			}
			b.Write(binary.LittleEndian.AppendUint32(nil, uint32(offerSize)))
			bidPrice, err := toPrice(e["BidPrice"])
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].BidPrice: %w", i, j, err)
			}
			b.Write(binary.LittleEndian.AppendUint64(nil, uint64(bidPrice)))
			offerPrice, err := toPrice(e["OfferPrice"])
			if err != nil {
				return fmt.Errorf("QuoteSets[%d].QuoteEntries[%d].OfferPrice: %w", i, j, err)
			}
			b.Write(binary.LittleEndian.AppendUint64(nil, uint64(offerPrice)))
		}
	}
	return nil
}

func encodeField(b *bytes.Buffer, f fieldSpec, v any) error {
	switch f.Type {
	case typeChar:
		s, err := toString(v)
		if err != nil {
			return err
		}
		if len(s) > 1 {
			return fmt.Errorf("char value %q is longer than one byte", s)
		}
		if s == "" {
			b.WriteByte(0)
		} else {
			b.WriteByte(s[0])
		}
	case typeString:
		s, err := toString(v)
		if err != nil {
			return err
		}
		out, err := appendStringN(nil, s, f.Size)
		if err != nil {
			return err
		}
		b.Write(out)
	case typeUInt8:
		n, err := toUint8(v)
		if err != nil {
			return err
		}
		b.WriteByte(n)
	case typeInt8:
		n, err := toInt64(v)
		if err != nil {
			return err
		}
		if n < math.MinInt8 || n > math.MaxInt8 {
			return fmt.Errorf("value %d out of range for Int8", n)
		}
		b.WriteByte(byte(int8(n)))
	case typeUInt16:
		n, err := toUint64(v)
		if err != nil {
			return err
		}
		if n > math.MaxUint16-1 {
			return fmt.Errorf("value %d out of range for UInt16", n)
		}
		b.Write(binary.LittleEndian.AppendUint16(nil, uint16(n)))
	case typeInt16:
		n, err := toInt64(v)
		if err != nil {
			return err
		}
		if n < math.MinInt16 || n > math.MaxInt16 {
			return fmt.Errorf("value %d out of range for Int16", n)
		}
		b.Write(binary.LittleEndian.AppendUint16(nil, uint16(int16(n))))
	case typeUInt32:
		n, err := toUint64(v)
		if err != nil {
			return err
		}
		if n > math.MaxUint32-1 {
			return fmt.Errorf("value %d out of range for UInt32", n)
		}
		b.Write(binary.LittleEndian.AppendUint32(nil, uint32(n)))
	case typeInt32:
		n, err := toInt32(v)
		if err != nil {
			return err
		}
		b.Write(binary.LittleEndian.AppendUint32(nil, uint32(n)))
	case typeUInt64:
		n, err := toUint64(v)
		if err != nil {
			return err
		}
		if n == math.MaxUint64 {
			return fmt.Errorf("value is the UInt64 null value")
		}
		b.Write(binary.LittleEndian.AppendUint64(nil, n))
	case typeInt64:
		n, err := toInt64(v)
		if err != nil {
			return err
		}
		if n == math.MinInt64 {
			return fmt.Errorf("value is the Int64 null value")
		}
		b.Write(binary.LittleEndian.AppendUint64(nil, uint64(n)))
	case typePrice:
		n, err := toPrice(v)
		if err != nil {
			return err
		}
		b.Write(binary.LittleEndian.AppendUint64(nil, uint64(n)))
	case typeTimestamp:
		t, err := toTime(v)
		if err != nil {
			return err
		}
		b.Write(binary.LittleEndian.AppendUint64(nil, timestampValue(t)))
	default:
		return fmt.Errorf("unsupported field type %d", f.Type)
	}
	return nil
}

func setBit(pm []byte, bp int) {
	if bp < 0 || bp >= len(pm)*8 {
		return
	}
	pm[bp/8] |= 1 << (7 - uint(bp%8))
}

func boolByte(v bool) byte {
	if v {
		return 1
	}
	return 0
}

func timestampValue(t time.Time) uint64 {
	if t.IsZero() {
		return 0
	}
	return uint64(t.UnixNano() / 1000 * 1000)
}

func appendStringN(dst []byte, s string, n int) ([]byte, error) {
	if len(s) >= n {
		return nil, fmt.Errorf("string %q may not occupy all %d bytes (a null terminator is required)", s, n)
	}
	dst = append(dst, s...)
	for i := len(s); i < n; i++ {
		dst = append(dst, 0)
	}
	return dst, nil
}

func toString(v any) (string, error) {
	switch s := v.(type) {
	case string:
		return s, nil
	case []byte:
		return string(s), nil
	case json.Number:
		return s.String(), nil
	case fmt.Stringer:
		return s.String(), nil
	case int:
		return strconv.Itoa(s), nil
	case int64:
		return strconv.FormatInt(s, 10), nil
	case uint64:
		return strconv.FormatUint(s, 10), nil
	default:
		return "", fmt.Errorf("expected a string, got %T", v)
	}
}

func toUint8(v any) (byte, error) {
	n, err := toUint64(v)
	if err != nil {
		return 0, err
	}
	if n > math.MaxUint8-1 {
		return 0, fmt.Errorf("value %d out of range for UInt8", n)
	}
	return byte(n), nil
}

func toInt32(v any) (int32, error) {
	n, err := toInt64(v)
	if err != nil {
		return 0, err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, fmt.Errorf("value %d out of range for Int32", n)
	}
	return int32(n), nil
}

func toUint64(v any) (uint64, error) {
	switch n := v.(type) {
	case json.Number:
		return strconv.ParseUint(n.String(), 10, 64)
	case string:
		return strconv.ParseUint(strings.TrimSpace(n), 10, 64)
	case int:
		if n < 0 {
			return 0, fmt.Errorf("negative value %d for unsigned field", n)
		}
		return uint64(n), nil
	case int64:
		if n < 0 {
			return 0, fmt.Errorf("negative value %d for unsigned field", n)
		}
		return uint64(n), nil
	case uint:
		return uint64(n), nil
	case uint8:
		return uint64(n), nil
	case uint16:
		return uint64(n), nil
	case uint32:
		return uint64(n), nil
	case uint64:
		return n, nil
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || math.Trunc(n) != n {
			return 0, fmt.Errorf("value %v is not an unsigned integer", n)
		}
		if n >= 18446744073709551616.0 {
			return 0, fmt.Errorf("value %v out of range for UInt64", n)
		}
		return uint64(n), nil
	case float32:
		return toUint64(float64(n))
	default:
		return 0, fmt.Errorf("expected an unsigned integer, got %T", v)
	}
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case json.Number:
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i, nil
		}
		f, err := n.Float64()
		if err != nil {
			return 0, err
		}
		return floatToInt64(f)
	case string:
		s := strings.TrimSpace(n)
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i, nil
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, err
		}
		return floatToInt64(f)
	case int:
		return int64(n), nil
	case int8:
		return int64(n), nil
	case int16:
		return int64(n), nil
	case int32:
		return int64(n), nil
	case int64:
		return n, nil
	case uint8:
		return int64(n), nil
	case uint16:
		return int64(n), nil
	case uint32:
		return int64(n), nil
	case uint64:
		if n > math.MaxInt64 {
			return 0, fmt.Errorf("value %d out of range for Int64", n)
		}
		return int64(n), nil
	case float64:
		return floatToInt64(n)
	case float32:
		return floatToInt64(float64(n))
	default:
		return 0, fmt.Errorf("expected a signed integer, got %T", v)
	}
}

func floatToInt64(f float64) (int64, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return 0, fmt.Errorf("value %v is not an integer", f)
	}
	if f < math.MinInt64 || f >= 9223372036854775808.0 {
		return 0, fmt.Errorf("value %v out of range for Int64", f)
	}
	return int64(f), nil
}

// toPrice converts a decimal price to the wire's 6 implied decimal places.
func toPrice(v any) (int64, error) {
	s := numericString(v)
	if s == "" {
		return 0, fmt.Errorf("expected a price, got %T", v)
	}
	if strings.ContainsAny(s, ".eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid price %q: %w", s, err)
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, fmt.Errorf("invalid price %q", s)
		}
		return int64(math.Round(f * 1e6)), nil
	}
	i, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		f, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return 0, fmt.Errorf("invalid price %q: %w", s, err)
		}
		return int64(math.Round(f * 1e6)), nil
	}
	if i > math.MaxInt64/1000000 || i < math.MinInt64/1000000 {
		return 0, fmt.Errorf("price %d overflows after scaling", i)
	}
	return i * 1e6, nil
}

func numericString(v any) string {
	switch n := v.(type) {
	case json.Number:
		return n.String()
	case string:
		return strings.TrimSpace(n)
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	case uint64:
		return strconv.FormatUint(n, 10)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(n), 'f', -1, 32)
	default:
		return ""
	}
}

func toTime(v any) (time.Time, error) {
	switch t := v.(type) {
	case time.Time:
		return t, nil
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}, fmt.Errorf("empty timestamp")
		}
		parsed, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid timestamp %q: %w", s, err)
		}
		return parsed, nil
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid timestamp %q: %w", t.String(), err)
		}
		return time.Unix(0, n), nil
	case int64:
		return time.Unix(0, t), nil
	default:
		return time.Time{}, fmt.Errorf("expected a timestamp, got %T", v)
	}
}
