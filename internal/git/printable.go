package git

import (
	"strings"
	"unicode/utf8"
)

// Text from a repository is untrusted (docs/security.md): git accepts ESC and
// other control bytes in messages, author names and paths, and go-git lists
// ref names from packed-refs without checking them. Every string this package
// hands to the UI passes through line or block first, so no byte from the
// repository can start a terminal control sequence or reorder text.

// line makes s safe for a one-row field: a subject, name, email, ref or path.
// A tab becomes a space, a carriage return is dropped, and every other
// control character, C1 code, bidi control and invalid UTF-8 byte becomes
// U+FFFD, a visible single-cell stand-in. A newline is replaced too, so a
// field can't add a row.
func line(s string) string { return printable(s, false) }

// block is line for text shown over several rows: a full commit message or a
// diff. It keeps newlines and tabs (lipgloss expands tabs when it renders).
func block(s string) string { return printable(s, true) }

func printable(s string, multiline bool) string {
	if isPrintable(s, multiline) {
		return s // the common case: no copy
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s { // invalid UTF-8 arrives as utf8.RuneError, one per byte
		switch {
		case r == '\r':
			// Dropped, not replaced: CRLF commits are common, and a lone CR
			// could only move the cursor back over the row.
		case multiline && (r == '\n' || r == '\t'):
			b.WriteRune(r)
		case r == '\t':
			b.WriteByte(' ')
		case unsafe(r):
			b.WriteRune(utf8.RuneError)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isPrintable reports whether printable would return s unchanged. It runs on
// every loaded string, so it checks ASCII bytes without decoding them.
func isPrintable(s string, multiline bool) bool {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if (c < 0x20 || c == 0x7f) && !(multiline && (c == '\n' || c == '\t')) {
				return false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if (r == utf8.RuneError && size == 1) || unsafe(r) {
			return false
		}
		i += size
	}
	return true
}

// unsafe reports whether a terminal may treat r as a control rather than
// print it: C0 controls, DEL, C1 controls (U+0080–U+009F, which 8-bit
// terminals read as CSI, OSC and friends) and the bidi controls that reorder
// text on screen (Trojan Source, CVE-2021-42574).
func unsafe(r rune) bool {
	switch {
	case r < 0x20, r == 0x7f, r >= 0x80 && r <= 0x9f:
		return true
	case r == 0x061c, r == 0x200e, r == 0x200f, // ALM, LRM, RLM
		r >= 0x202a && r <= 0x202e, // LRE, RLE, PDF, LRO, RLO
		r >= 0x2066 && r <= 0x2069: // LRI, RLI, FSI, PDI
		return true
	}
	return false
}
