package query

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Colours of a query, the same in the query line, the footer and the result
// panel: the qualifier is dim, so the value reads first; a hiding qualifier
// is red; search text has the pink of the match marks in the graph and the
// timeline.
var (
	styles = [...]lipgloss.Style{
		plain:         lipgloss.NewStyle(),
		partQualifier: lipgloss.NewStyle().Foreground(lipgloss.Color("244")),
		value:         lipgloss.NewStyle().Foreground(lipgloss.Color("255")),
		hide:          lipgloss.NewStyle().Foreground(lipgloss.Color("203")),
		hideValue:     lipgloss.NewStyle().Foreground(lipgloss.Color("210")),
		searchText:    lipgloss.NewStyle().Foreground(lipgloss.Color("205")),
	}
	cursorStyle = lipgloss.NewStyle().Reverse(true)
)

// part is what a rune of the query is: it picks the rune's style.
type part int

const (
	plain part = iota
	partQualifier
	value
	hide
	hideValue
	searchText
)

// Highlight colours a query line for display.
func Highlight(line string) string {
	return render([]rune(line), -1)
}

// render colours runes and, when cursor >= 0, draws the cursor on that rune
// or, at the end, as a block after the line.
func render(runes []rune, cursor int) string {
	parts := make([]part, len(runes)) // plain by default
	for _, sp := range spans(runes) {
		classify(parts[sp[0]:sp[1]], string(runes[sp[0]:sp[1]]))
	}

	var b strings.Builder
	for i := 0; i < len(runes); {
		if i == cursor {
			b.WriteString(cursorStyle.Render(string(runes[i])))
			i++
			continue
		}
		// One run of the same style, stopping at the cursor.
		j := i + 1
		for j < len(runes) && j != cursor && parts[j] == parts[i] {
			j++
		}
		b.WriteString(styles[parts[i]].Render(string(runes[i:j])))
		i = j
	}
	if cursor == len(runes) {
		b.WriteString(cursorStyle.Render(" "))
	}
	return b.String()
}

// classify sets the parts of one token's runes.
func classify(parts []part, token string) {
	fill := func(from, to int, p part) {
		for i := from; i < to; i++ {
			parts[i] = p
		}
	}
	rest, hidden := negated(token)
	name, val := splitQualifier(rest)
	if name == "" {
		fill(0, len(parts), searchText)
		return
	}
	split := len(parts) - len([]rune(val))
	if hidden {
		fill(0, split, hide)
		fill(split, len(parts), hideValue)
		return
	}
	fill(0, split, partQualifier)
	fill(split, len(parts), value)
}
