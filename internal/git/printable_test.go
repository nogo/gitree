package git

import "testing"

func TestPrintable(t *testing.T) {
	const ff = "\uFFFD"
	tests := []struct {
		name       string
		in         string
		line, blck string
	}{
		{"plain text stays", "fix: parse dates", "fix: parse dates", "fix: parse dates"},
		{"non-ASCII text stays", "Jürgen 日本 🚀", "Jürgen 日本 🚀", "Jürgen 日本 🚀"},
		{"CSI clear screen", "a\x1b[2Jb", "a" + ff + "[2Jb", "a" + ff + "[2Jb"},
		{"OSC 52 clipboard", "\x1b]52;c;ZWNobw==\x07", ff + "]52;c;ZWNobw==" + ff, ff + "]52;c;ZWNobw==" + ff},
		{"OSC 8 link", "\x1b]8;;http://x\x1b\\y", ff + "]8;;http://x" + ff + "\\y", ff + "]8;;http://x" + ff + "\\y"},
		{"C1 CSI as UTF-8", "a\u009b2Jb", "a" + ff + "2Jb", "a" + ff + "2Jb"},
		{"raw 8-bit CSI byte", "a\x9b2Jb", "a" + ff + "2Jb", "a" + ff + "2Jb"},
		{"DEL", "a\x7fb", "a" + ff + "b", "a" + ff + "b"},
		{"bidi override", "admin\u202Enigeb", "admin" + ff + "nigeb", "admin" + ff + "nigeb"},
		{"bidi isolate and marks", "\u2066x\u2069\u200E\u200F\u061C", ff + "x" + ff + ff + ff + ff, ff + "x" + ff + ff + ff + ff},
		{"newline adds no row in a line", "a\nb", "a" + ff + "b", "a\nb"},
		{"tab", "a\tb", "a b", "a\tb"},
		{"CRLF", "a\r\nb\r", "a" + ff + "b", "a\nb"},
		{"lone CR can't overwrite the row", "safe\revil", "safeevil", "safeevil"},
		{"bell and backspace", "a\x07\x08b", "a" + ff + ff + "b", "a" + ff + ff + "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := line(tt.in); got != tt.line {
				t.Errorf("line(%q) = %q, want %q", tt.in, got, tt.line)
			}
			if got := block(tt.in); got != tt.blck {
				t.Errorf("block(%q) = %q, want %q", tt.in, got, tt.blck)
			}
		})
	}
}

func BenchmarkPrintable_Clean(b *testing.B) {
	s := "insights: add overview, people and branches pages on keys 1-4"
	for b.Loop() {
		_ = line(s)
	}
}
