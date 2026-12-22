package generate

import (
	"strings"
	"testing"
)

func TestParseTemplate(t *testing.T) {
	body := "35=D\x0111={ClOrdID}\x0155={Symbol}\x0138={Qty}"
	toks, err := ParseTemplate(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(toks) != 4 {
		t.Fatalf("got %d tokens", len(toks))
	}
	if toks[1].Placeholder != "ClOrdID" {
		t.Fatalf("got %q", toks[1].Placeholder)
	}
	if toks[0].Text != "35=D" {
		t.Fatalf("got %q", toks[0].Text)
	}
	if toks[1].Text != "\x0111=" {
		t.Fatalf("got %q", toks[1].Text)
	}
}

func TestParseBinaryTemplate(t *testing.T) {
	toks, err := ParseTemplate("0102{OrderID}0A")
	if err != nil {
		t.Fatal(err)
	}
	if len(toks) != 3 || toks[1].Placeholder != "OrderID" {
		t.Fatalf("got %+v", toks)
	}
}

func TestParseFixedSuffixLiteral(t *testing.T) {
	toks, err := ParseTemplate("35=D\x0111={ClOrdID}-SUF\x0155={Symbol}")
	if err != nil {
		t.Fatal(err)
	}
	if len(toks) != 4 {
		t.Fatalf("got %d tokens: %+v", len(toks), toks)
	}
	if toks[2].Text != "-SUF" || toks[2].Placeholder != "" {
		t.Fatalf("got %+v", toks[2])
	}
	if toks[3].Text != "\x0155=" || toks[3].Placeholder != "Symbol" {
		t.Fatalf("got %+v", toks[3])
	}
}

func TestParseJSONTemplate(t *testing.T) {
	body := `{"MsgType":12,"ClientOrderID":"{ClOrdID}","SecurityID":{SecurityID},"Text":"a { literal } brace"}`
	toks, err := ParseTemplate(body)
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	values := map[string]string{"ClOrdID": "1", "SecurityID": "1001"}
	var got strings.Builder
	for _, tok := range toks {
		got.WriteString(tok.Text)
		if tok.Placeholder != "" {
			got.WriteString(values[tok.Placeholder])
		}
	}
	want := `{"MsgType":12,"ClientOrderID":"1","SecurityID":1001,"Text":"a { literal } brace"}`
	if got.String() != want {
		t.Fatalf("got %q, want %q", got.String(), want)
	}
}

func TestParseJSONTemplateLeavesUnknownBraces(t *testing.T) {
	body := `{"MsgType":6,"Text":"{not json placeholder?}"}`
	toks, err := ParseTemplate(body)
	if err != nil {
		t.Fatalf("ParseTemplate: %v", err)
	}
	var got strings.Builder
	for _, tok := range toks {
		got.WriteString(tok.Text)
		got.WriteString(tok.Placeholder)
	}
	if got.String() != body {
		t.Fatalf("got %q, want %q", got.String(), body)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := ParseTemplate("11={ClOrdID"); err == nil {
		t.Fatal("expected error for unmatched {")
	}

	invalid := []string{
		"11=ClOrdID}",
		"35=D\x0111={A}{B}",
		"35=D\x0111={A",
	}
	for _, body := range invalid {
		if _, err := ParseTemplate(body); err == nil {
			t.Errorf("expected error for %q", body)
		}
	}
}

func TestParseTemplateReconstruction(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		values map[string]string
		want   string
	}{
		{
			name:   "fix",
			body:   "35=D\x0111={ClOrdID}\x0155={Symbol}\x0138={Qty}",
			values: map[string]string{"ClOrdID": "abc", "Symbol": "AAPL", "Qty": "100"},
			want:   "35=D\x0111=abc\x0155=AAPL\x0138=100",
		},
		{
			name:   "binary",
			body:   "0102{OrderID}0A",
			values: map[string]string{"OrderID": "abc"},
			want:   "0102abc0A",
		},
		{
			name:   "fixed suffix",
			body:   "35=D\x0111={ClOrdID}-SUF\x0155={Symbol}",
			values: map[string]string{"ClOrdID": "abc", "Symbol": "AAPL"},
			want:   "35=D\x0111=abc-SUF\x0155=AAPL",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toks, err := ParseTemplate(tt.body)
			if err != nil {
				t.Fatal(err)
			}

			var got strings.Builder
			for _, tok := range toks {
				got.WriteString(tok.Text)
				if tok.Placeholder != "" {
					got.WriteString(tt.values[tok.Placeholder])
				}
			}
			if got.String() != tt.want {
				t.Fatalf("got %q, want %q", got.String(), tt.want)
			}
		})
	}
}
