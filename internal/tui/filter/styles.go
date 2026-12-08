package filter

import "github.com/charmbracelet/lipgloss"

var (
	FilterStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(1, 2)

	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	SelectedStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("237")).
			Foreground(lipgloss.Color("255"))

	CheckedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("156"))

	UncheckedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	HintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
)

// maxOverlayWidth caps a filter box: its entries are short names, and a
// full-width box would hide the whole graph for no gain.
const maxOverlayWidth = 60

// overlayWidth is the inner width of a filter box in a terminal this wide.
func overlayWidth(termWidth int) int {
	return min(max(termWidth-6, 30), maxOverlayWidth)
}
