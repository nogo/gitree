package graph

import "github.com/charmbracelet/lipgloss"

var (
	BadgeStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("237")).
			Foreground(lipgloss.Color("252"))

	OriginBadgeStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("22")).
				Foreground(lipgloss.Color("252"))

	HeadBadgeStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("161")).
			Foreground(lipgloss.Color("255")).
			Bold(true)

	TagBadgeStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("220")).
			Foreground(lipgloss.Color("0"))

	// MoreBadgeStyle marks the "+N" count of badges that didn't fit.
	MoreBadgeStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("245"))
)
