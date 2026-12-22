// Package seed installs a set of default messages (templates) and the field
// rules that populate them, so a fresh environment has usable content.
package seed

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"strings"

	"example.com/loadtest/internal/generate"
	"example.com/loadtest/internal/store"
)

// Store is the subset of the persistence layer needed to seed defaults. *store.DB
// satisfies it.
type Store interface {
	GetTemplate(ctx context.Context, id string) (store.TemplateRecord, error)
	CreateTemplate(ctx context.Context, t store.TemplateRecord) error
	ListRules(ctx context.Context, templateID string) ([]store.RuleRecord, error)
	CreateRule(ctx context.Context, r store.RuleRecord) error
}

// Fixed IDs keep seeding idempotent across restarts.
const (
	fixNewID    = "11111111-1111-4111-8111-000000000001"
	fixAmendID  = "11111111-1111-4111-8111-000000000002"
	fixCancelID = "11111111-1111-4111-8111-000000000003"
	binNewID    = "11111111-1111-4111-8111-000000000004"
	binAmendID  = "11111111-1111-4111-8111-000000000005"
	binCancelID = "11111111-1111-4111-8111-000000000006"
	binQuoteID  = "11111111-1111-4111-8111-000000000007"

	binOptNewID   = "11111111-1111-4111-8111-000000000008"
	binOptAmendID = "11111111-1111-4111-8111-000000000009"
	binOptQuoteID = "11111111-1111-4111-8111-000000000010"
)

type rule struct {
	Field  string
	Type   string
	Params map[string]any
}

type message struct {
	ID       string
	Name     string
	Protocol string
	Body     string
	Rules    []rule
}

func soh(fields ...string) string { return strings.Join(fields, "\x01") }

func weighted(values map[string]any) map[string]any { return map[string]any{"values": values} }

func choose(values ...any) map[string]any { return map[string]any{"values": values} }

func ref(templateID, fallbackPrefix string, fallbackStart int) map[string]any {
	return refTo(templateID, "ClOrdID", fallbackPrefix, fallbackStart, 1)
}

// refTo references a field on a previously generated message. A zero step makes
// the fallback a constant, which is useful for fields that must match the
// original order (security, side).
func refTo(templateID, field, fallbackPrefix string, fallbackStart, fallbackStep int) map[string]any {
	return map[string]any{
		"ref_field":       field,
		"template_id":     templateID,
		"mode":            "previous",
		"max_lookback":    1000,
		"fallback_prefix": fallbackPrefix,
		"fallback_start":  fallbackStart,
		"fallback_step":   fallbackStep,
	}
}

// defaults returns the built-in messages. Every placeholder has a rule.
func defaults() []message {
	symbols := weighted(map[string]any{"ALI": 6, "CUP": 3, "ZNC": 1})
	return []message{
		{
			ID: fixNewID, Name: "FIX New Order Single", Protocol: "fix",
			Body: soh("35=D", "11={ClOrdID}", "55={Symbol}", "54={Side}", "38={Qty}", "44={Price}", "40={OrdType}", "59=0"),
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "ORD", "start": 1, "step": 1}},
				{"Symbol", "weighted", symbols},
				{"Side", "choice", choose("1", "2")},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 1000}},
				{"Price", "decimal_range", map[string]any{"min": 100, "max": 10000, "decimals": 2}},
				{"OrdType", "choice", choose("1", "2")},
			},
		},
		{
			ID: fixAmendID, Name: "FIX Order Cancel/Replace (Amend)", Protocol: "fix",
			Body: soh("35=G", "11={ClOrdID}", "41={OrigClOrdID}", "55={Symbol}", "54={Side}", "38={Qty}", "44={Price}", "40={OrdType}"),
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "AMD", "start": 1, "step": 1}},
				{"OrigClOrdID", "ref", ref(fixNewID, "ORD", 1)},
				{"Symbol", "weighted", symbols},
				{"Side", "choice", choose("1", "2")},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 1000}},
				{"Price", "decimal_range", map[string]any{"min": 100, "max": 10000, "decimals": 2}},
				{"OrdType", "choice", choose("1", "2")},
			},
		},
		{
			ID: fixCancelID, Name: "FIX Order Cancel Request", Protocol: "fix",
			Body: soh("35=F", "11={ClOrdID}", "41={OrigClOrdID}", "55={Symbol}"),
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "CXL", "start": 1, "step": 1}},
				{"OrigClOrdID", "ref", ref(fixNewID, "ORD", 1)},
				{"Symbol", "weighted", symbols},
			},
		},
		{
			ID: binNewID, Name: "Binary New Order", Protocol: "lme",
			Body: `{"MsgType":12,"ClientOrderID":"{ClOrdID}","SecurityID":{SecurityID},"Side":{Side},"OrderQuantity":{Qty},"OrderType":2,"OrderPrice":{Price},"TimeInForce":0,"OrderRestrictions":"D","OrderCapacity":"P","AccountType":3,"OriginationTrader":"{Trader}","InvestmentDecisionWithinFirm":1,"ExecutionWithinFirm":1,"BrokerClientID":"B1"}`,
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "", "start": 1, "step": 1}},
				{"SecurityID", "choice", choose("1001", "1002")},
				{"Side", "choice", choose("1", "2")},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 1000}},
				{"Price", "decimal_range", map[string]any{"min": 100, "max": 1000, "decimals": 6}},
				{"Trader", "choice", choose("T1", "T2")},
			},
		},
		{
			ID: binAmendID, Name: "Binary Amend", Protocol: "lme",
			Body: `{"MsgType":13,"ClientOrderID":"{ClOrdID}","OriginalClientOrderID":"{OrigClOrdID}","SecurityID":{SecurityID},"Side":{Side},"OrderQuantity":{Qty},"OrderType":2,"OrderPrice":{Price},"TimeInForce":0,"OrderRestrictions":"D","OrderCapacity":"P","AccountType":3,"OriginationTrader":"{Trader}","InvestmentDecisionWithinFirm":1,"ExecutionWithinFirm":1,"BrokerClientID":"B1"}`,
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "AMD", "start": 1, "step": 1}},
				{"OrigClOrdID", "ref", refTo(binNewID, "ClOrdID", "", 1, 1)},
				{"SecurityID", "ref", refTo(binNewID, "SecurityID", "", 1001, 0)},
				{"Side", "ref", refTo(binNewID, "Side", "", 1, 0)},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 1000}},
				{"Price", "decimal_range", map[string]any{"min": 100, "max": 1000, "decimals": 6}},
				{"Trader", "ref", refTo(binNewID, "Trader", "T", 1, 0)},
			},
		},
		{
			ID: binCancelID, Name: "Binary Cancel", Protocol: "lme",
			Body: `{"MsgType":15,"ClientOrderID":"{ClOrdID}","OriginalClientOrderID":"{OrigClOrdID}","SecurityID":{SecurityID},"Side":{Side}}`,
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "CXL", "start": 1, "step": 1}},
				{"OrigClOrdID", "ref", refTo(binNewID, "ClOrdID", "", 1, 1)},
				{"SecurityID", "ref", refTo(binNewID, "SecurityID", "", 1001, 0)},
				{"Side", "ref", refTo(binNewID, "Side", "", 1, 0)},
			},
		},
		{
			ID: binQuoteID, Name: "Binary Mass Quote", Protocol: "lme",
			Body: `{"MsgType":22,"QuoteID":"{QuoteID}","AccountType":3,"OrderRestrictions":"D","OrderCapacity":"P","OriginationTrader":"{Trader}","ExecutionDecisionWithinFirm":1,"BrokerClientID":"B1","QuoteSets":[{"SecurityID":{SecurityID},"QuoteEntries":[{"QuoteEntryID":1,"QuotePriceLevel":1,"BidSize":{BidSz},"OfferSize":{AskSz},"BidPrice":{BidPx},"OfferPrice":{AskPx}}]}]}`,
			Rules: []rule{
				{"QuoteID", "seq", map[string]any{"prefix": "Q", "start": 1, "step": 1}},
				{"SecurityID", "choice", choose("1001", "1002")},
				{"Trader", "choice", choose("T1", "T2")},
				{"BidPx", "decimal_range", map[string]any{"min": 100, "max": 500, "decimals": 6}},
				{"AskPx", "decimal_range", map[string]any{"min": 501, "max": 1000, "decimals": 6}},
				{"BidSz", "int_range", map[string]any{"min": 1, "max": 1000}},
				{"AskSz", "int_range", map[string]any{"min": 1, "max": 1000}},
			},
		},
		{
			ID: binOptNewID, Name: "Binary Option New Order (Limit)", Protocol: "lme",
			Body: `{"MsgType":12,"ClientOrderID":"{ClOrdID}","SecurityID":{SecurityID},"Side":{Side},"OrderQuantity":{Qty},"OrderType":2,"OrderPrice":{Price},"TimeInForce":0,"OrderRestrictions":"D","OrderCapacity":"P","AccountType":3,"OriginationTrader":"{Trader}","InvestmentDecisionWithinFirm":1,"ExecutionWithinFirm":1,"BrokerClientID":"B1"}`,
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "OPT", "start": 1, "step": 1}},
				{"SecurityID", "choice", choose("2001", "2002")},
				{"Side", "choice", choose("1", "2")},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 100}},
				{"Price", "decimal_range", map[string]any{"min": 1, "max": 100, "decimals": 6}},
				{"Trader", "choice", choose("T1", "T2")},
			},
		},
		{
			ID: binOptAmendID, Name: "Binary Option Amend (Limit)", Protocol: "lme",
			Body: `{"MsgType":13,"ClientOrderID":"{ClOrdID}","OriginalClientOrderID":"{OrigClOrdID}","SecurityID":{SecurityID},"Side":{Side},"OrderQuantity":{Qty},"OrderType":2,"OrderPrice":{Price},"TimeInForce":0,"OrderRestrictions":"D","OrderCapacity":"P","AccountType":3,"OriginationTrader":"{Trader}","InvestmentDecisionWithinFirm":1,"ExecutionWithinFirm":1,"BrokerClientID":"B1"}`,
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "OPTA", "start": 1, "step": 1}},
				{"OrigClOrdID", "ref", refTo(binOptNewID, "ClOrdID", "OPT", 1, 1)},
				{"SecurityID", "ref", refTo(binOptNewID, "SecurityID", "", 2001, 0)},
				{"Side", "ref", refTo(binOptNewID, "Side", "", 1, 0)},
				{"Qty", "int_range", map[string]any{"min": 1, "max": 100}},
				{"Price", "decimal_range", map[string]any{"min": 1, "max": 100, "decimals": 6}},
				{"Trader", "ref", refTo(binOptNewID, "Trader", "T", 1, 0)},
			},
		},
		{
			ID: binOptQuoteID, Name: "Binary Option Mass Quote", Protocol: "lme",
			Body: `{"MsgType":22,"QuoteID":"{QuoteID}","AccountType":3,"OrderRestrictions":"D","OrderCapacity":"P","OriginationTrader":"{Trader}","ExecutionDecisionWithinFirm":1,"BrokerClientID":"B1","QuoteSets":[{"SecurityID":{SecurityID},"QuoteEntries":[{"QuoteEntryID":1,"QuotePriceLevel":1,"BidSize":{BidSz},"OfferSize":{AskSz},"BidPrice":{BidPx},"OfferPrice":{AskPx}}]}]}`,
			Rules: []rule{
				{"QuoteID", "seq", map[string]any{"prefix": "OPTQ", "start": 1, "step": 1}},
				{"SecurityID", "choice", choose("2001", "2002")},
				{"Trader", "choice", choose("T1", "T2")},
				{"BidPx", "decimal_range", map[string]any{"min": 1, "max": 50, "decimals": 6}},
				{"AskPx", "decimal_range", map[string]any{"min": 51, "max": 100, "decimals": 6}},
				{"BidSz", "int_range", map[string]any{"min": 1, "max": 100}},
				{"AskSz", "int_range", map[string]any{"min": 1, "max": 100}},
			},
		},
	}
}

// LoadDefaults creates missing default messages and rules. It is idempotent:
// existing templates are left untouched, and rules are only added when a field
// has no rule yet. It returns how many messages and rules were created.
func LoadDefaults(ctx context.Context, s Store) (createdMessages, createdRules int, err error) {
	for _, msg := range defaults() {
		if err := checkRuleCoverage(msg); err != nil {
			return createdMessages, createdRules, err
		}

		if _, err := s.GetTemplate(ctx, msg.ID); err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				return createdMessages, createdRules, fmt.Errorf("get message %q: %w", msg.Name, err)
			}
			rec := store.TemplateRecord{ID: msg.ID, Name: msg.Name, Protocol: msg.Protocol, Body: msg.Body}
			if err := s.CreateTemplate(ctx, rec); err != nil {
				return createdMessages, createdRules, fmt.Errorf("create message %q: %w", msg.Name, err)
			}
			createdMessages++
		}

		existing, err := s.ListRules(ctx, msg.ID)
		if err != nil {
			return createdMessages, createdRules, fmt.Errorf("list rules for %q: %w", msg.Name, err)
		}
		fields := make(map[string]bool, len(existing))
		for _, r := range existing {
			fields[r.Field] = true
		}

		for _, r := range msg.Rules {
			if fields[r.Field] {
				continue
			}
			rec := store.RuleRecord{
				ID:         ruleID(msg.ID, r.Field),
				TemplateID: msg.ID,
				Field:      r.Field,
				Type:       r.Type,
				Params:     r.Params,
			}
			if err := s.CreateRule(ctx, rec); err != nil {
				return createdMessages, createdRules, fmt.Errorf("create rule %s.%s: %w", msg.Name, r.Field, err)
			}
			createdRules++
		}
	}
	return createdMessages, createdRules, nil
}

// ruleID derives a stable UUID (version 5 style) from the template and field so
// adding rules to a previously seeded database cannot collide with the
// sequential IDs used by older releases.
func ruleID(templateID, field string) string {
	sum := sha1.Sum([]byte(templateID + "\x00" + field))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// checkRuleCoverage verifies every placeholder in a message has a default rule.
func checkRuleCoverage(msg message) error {
	tokens, err := generate.ParseTemplate(msg.Body)
	if err != nil {
		return fmt.Errorf("parse message %q: %w", msg.Name, err)
	}
	have := make(map[string]bool, len(msg.Rules))
	for _, r := range msg.Rules {
		have[r.Field] = true
	}
	for _, tok := range tokens {
		if tok.Placeholder != "" && !have[tok.Placeholder] {
			return fmt.Errorf("message %q is missing a default rule for %q", msg.Name, tok.Placeholder)
		}
	}
	return nil
}
