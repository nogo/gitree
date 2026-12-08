// Package text provides text manipulation utilities for TUI rendering.
// Centralizes ANSI-aware string operations to avoid duplication.
package text

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Width returns the display width of a string, excluding ANSI escape codes.
func Width(s string) int {
	count := 0
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			continue
		}
		if inEscape {
			if r == 'm' {
				inEscape = false
			}
			continue
		}
		count++
	}
	return count
}

// Strip removes ANSI escape codes from a string.
func Strip(s string) string {
	var result strings.Builder
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			continue
		}
		if inEscape {
			if r == 'm' {
				inEscape = false
			}
			continue
		}
		result.WriteRune(r)
	}
	return result.String()
}

// Truncate truncates a plain string to max runes, adding ellipsis if needed.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

// TruncateLeft cuts a plain string to max runes from the left, adding a leading
// ellipsis if needed. Use it for paths, where the end carries the meaning.
func TruncateLeft(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return "…" + string(runes[len(runes)-max+1:])
}

// TruncateAnsi truncates a string with ANSI codes to max display width.
// Adds a reset sequence at the end to prevent color leaking.
func TruncateAnsi(s string, max int) string {
	if max <= 0 {
		return ""
	}

	var result strings.Builder
	displayCount := 0
	inEscape := false
	truncated := false

	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
			result.WriteRune(r)
			continue
		}
		if inEscape {
			result.WriteRune(r)
			if r == 'm' {
				inEscape = false
			}
			continue
		}
		if displayCount >= max {
			truncated = true
			break
		}
		result.WriteRune(r)
		displayCount++
	}

	// Add reset sequence if truncated to prevent color leaking
	if truncated {
		result.WriteString("\x1b[0m")
	}

	return result.String()
}

// PadRight pads a string on the right to reach the target width.
func PadRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(runes))
}

// PadLeft pads a string on the left to reach the target width (right-align).
func PadLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) >= width {
		return s
	}
	return strings.Repeat(" ", width-len(runes)) + s
}

// PadRightAnsi pads a string with ANSI codes on the right to reach target display width.
func PadRightAnsi(s string, width int) string {
	if width <= 0 {
		return ""
	}
	displayLen := Width(s)
	if displayLen >= width {
		return s
	}
	return s + strings.Repeat(" ", width-displayLen)
}

// Fit truncates or pads a plain string to exactly the target width.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) == width {
		return s
	}
	if len(runes) > width {
		return Truncate(s, width)
	}
	return s + strings.Repeat(" ", width-len(runes))
}

// FitAnsi truncates or pads a string with ANSI codes to exactly the target display width.
// Adds a reset sequence before padding to prevent color leaking.
func FitAnsi(s string, width int) string {
	if width <= 0 {
		return ""
	}
	displayLen := Width(s)
	if displayLen == width {
		// Add reset to ensure colors don't leak
		if strings.Contains(s, "\x1b[") {
			return s + "\x1b[0m"
		}
		return s
	}
	if displayLen > width {
		return TruncateAnsi(s, width)
	}
	// Add reset before padding to prevent color leaking into padding spaces
	if strings.Contains(s, "\x1b[") {
		return s + "\x1b[0m" + strings.Repeat(" ", width-displayLen)
	}
	return s + strings.Repeat(" ", width-displayLen)
}

// FitLeft truncates or left-pads a plain string to exactly the target width (right-align).
func FitLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) == width {
		return s
	}
	if len(runes) > width {
		return string(runes[len(runes)-width:])
	}
	return strings.Repeat(" ", width-len(runes)) + s
}

// ContainsFold reports whether s contains sub, ignoring case. sub must be
// lowercase. An ASCII sub is matched without copying s, which keeps search
// over every commit message cheap; other subs fall back to strings.ToLower.
func ContainsFold(s, sub string) bool {
	for i := range len(sub) {
		if sub[i] >= utf8.RuneSelf {
			return strings.Contains(strings.ToLower(s), sub)
		}
	}
	n := len(sub)
	for i := 0; i+n <= len(s); i++ {
		j := 0
		for j < n && asciiLower(s[i+j]) == sub[j] {
			j++
		}
		if j == n {
			return true
		}
	}
	return false
}

func asciiLower(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// Count writes n with the singular or plural word: "1 commit", "3 commits".
func Count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
