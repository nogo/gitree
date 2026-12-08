package tui

import "github.com/charmbracelet/lipgloss"

var (
	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	HeaderDimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	HeaderHighlightStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("205"))

	FooterStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	SeparatorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("238"))

	ColumnHeaderStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("245"))

	HelpTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205"))

	HelpHintStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))

	ResultStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("245"))

	ResultCurrentStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("205"))

	SuggestionStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("236")).
			Foreground(lipgloss.Color("250"))

	SuggestionPickedStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("237")).
				Foreground(lipgloss.Color("205"))

	SuggestionMoreStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("236")).
				Foreground(lipgloss.Color("241"))

	ErrorStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("236")).
			Foreground(lipgloss.Color("203"))

	BorderStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62"))
)
