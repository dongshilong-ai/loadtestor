// Package seed installs a set of default messages (templates) and the field
// rules that populate them, so a fresh environment has usable content.
package seed

import (
	"context"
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
	return map[string]any{
		"ref_field":       "ClOrdID",
		"template_id":     templateID,
		"mode":            "previous",
		"max_lookback":    1000,
		"fallback_prefix": fallbackPrefix,
		"fallback_start":  fallbackStart,
		"fallback_step":   1,
	}
}

// defaults returns the built-in messages. Every placeholder has a rule.
func defaults() []message {
	symbols := weighted(map[string]any{"ALI": 6, "CUP": 3, "ZNC": 1})
	binSymbols := choose("414C49", "435550", "5A4E43") // ALI / CUP / ZNC in hex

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
			Body: "0100{ClOrdID}0A{Symbol}0B{Side}0C{Qty}0D{PriceTicks}FF",
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "", "start": 1000000000, "step": 1}},
				{"Symbol", "choice", binSymbols},
				{"Side", "choice", choose("31", "32")},
				{"Qty", "int_range", map[string]any{"min": 1000, "max": 9999}},
				{"PriceTicks", "int_range", map[string]any{"min": 100000, "max": 999999}},
			},
		},
		{
			ID: binAmendID, Name: "Binary Amend", Protocol: "lme",
			Body: "0200{ClOrdID}0A{OrigClOrdID}0B{Symbol}0C{Qty}0D{PriceTicks}FF",
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "", "start": 2000000000, "step": 1}},
				{"OrigClOrdID", "ref", ref(binNewID, "", 1000000000)},
				{"Symbol", "choice", binSymbols},
				{"Qty", "int_range", map[string]any{"min": 1000, "max": 9999}},
				{"PriceTicks", "int_range", map[string]any{"min": 100000, "max": 999999}},
			},
		},
		{
			ID: binCancelID, Name: "Binary Cancel", Protocol: "lme",
			Body: "0300{ClOrdID}0A{OrigClOrdID}0B{Symbol}FF",
			Rules: []rule{
				{"ClOrdID", "seq", map[string]any{"prefix": "", "start": 3000000000, "step": 1}},
				{"OrigClOrdID", "ref", ref(binNewID, "", 1000000000)},
				{"Symbol", "choice", binSymbols},
			},
		},
		{
			ID: binQuoteID, Name: "Binary Mass Quote", Protocol: "lme",
			Body: "0400{QuoteID}0A{Symbol}0B{BidPx}0C{AskPx}0D{BidSz}0E{AskSz}FF",
			Rules: []rule{
				{"QuoteID", "seq", map[string]any{"prefix": "", "start": 4000000000, "step": 1}},
				{"Symbol", "choice", binSymbols},
				{"BidPx", "int_range", map[string]any{"min": 100000, "max": 999999}},
				{"AskPx", "int_range", map[string]any{"min": 100000, "max": 999999}},
				{"BidSz", "int_range", map[string]any{"min": 1000, "max": 9999}},
				{"AskSz", "int_range", map[string]any{"min": 1000, "max": 9999}},
			},
		},
	}
}

// LoadDefaults creates missing default messages and rules. It is idempotent:
// existing templates are left untouched, and rules are only added when a field
// has no rule yet. It returns how many messages and rules were created.
func LoadDefaults(ctx context.Context, s Store) (createdMessages, createdRules int, err error) {
	ruleNum := 0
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
			ruleNum++
			if fields[r.Field] {
				continue
			}
			rec := store.RuleRecord{
				ID:         fmt.Sprintf("22222222-2222-4222-8222-%012d", ruleNum),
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
