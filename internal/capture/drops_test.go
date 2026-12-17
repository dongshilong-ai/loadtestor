package capture

import "testing"

func TestParseDrops(t *testing.T) {
	tests := []struct {
		name string
		line string
		want int
	}{
		{name: "nonzero", line: "1234 packets dropped by kernel", want: 1234},
		{name: "zero", line: "0 packets dropped by kernel", want: 0},
		{name: "empty", line: "", want: 0},
		{name: "garbage", line: "hello world", want: 0},
		{name: "surrounding text", line: "tcpdump: 57 packets dropped by kernel (some note)", want: 57},
		{name: "unparseable number", line: "999999999999999999999999 packets dropped by kernel", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseDrops(tt.line); got != tt.want {
				t.Fatalf("ParseDrops(%q) = %d, want %d", tt.line, got, tt.want)
			}
		})
	}
}
