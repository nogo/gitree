package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/nogo/gitree/internal/tui/text"
)

func (m Model) renderLayout() string {
	header := m.renderHeader()
	separator := m.renderSeparator()
	columnHeaders := m.renderColumnHeaders()
	content := m.renderContent()
	histogram := m.renderHistogram()
	footer := m.renderFooter()

	if histogram != "" {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			separator,
			columnHeaders,
			content,
			separator,
			histogram,
			footer,
		)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		separator,
		columnHeaders,
		content,
		separator,
		footer,
	)
}

func (m Model) renderHeader() string {
	title := HeaderStyle.Render("gitree")
	repoName := HeaderDimStyle.Render(filepath.Base(m.repoPath))

	spacing := max(m.width-lipgloss.Width(title)-lipgloss.Width(repoName), 1)

	return title + strings.Repeat(" ", spacing) + repoName
}

func (m Model) renderSeparator() string {
	return SeparatorStyle.Render(strings.Repeat("─", m.width))
}

func (m Model) renderColumnHeaders() string {
	// Use viewport layout for consistent column widths with content
	layout := m.list.ViewportLayout()

	// Build header row: cursor(empty) | Graph | Message | Author | Date | Hash
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", layout.Cursor)) // cursor column (empty)
	b.WriteString(text.Fit("Graph", layout.Graph))
	b.WriteString(" ")
	b.WriteString(text.Fit("Message", layout.Message))
	b.WriteString("  ")
	b.WriteString(text.FitLeft("Author", layout.Author))
	b.WriteString("  ")
	b.WriteString(text.FitLeft("Date", layout.Date))
	if layout.Hash > 0 {
		b.WriteString("  ")
		b.WriteString(text.FitLeft("Hash", layout.Hash))
	}

	return ColumnHeaderStyle.Render(b.String())
}

func (m Model) renderHistogram() string {
	if !m.HistogramVisible() {
		return ""
	}
	return m.HistogramView()
}

func (m Model) renderContent() string {
	return m.list.View()
}

func (m Model) renderInsightsLayout() string {
	header := m.renderInsightsHeader()
	separator := m.renderSeparator()
	// Always show existing data - loading indicator is in header
	content := m.insights.View()
	if content == "" {
		// Only show spinner text if no data yet (first load)
		content = m.SpinnerFrame() + " Loading insights..."
	}
	histogram := m.renderHistogram()
	footer := m.renderInsightsFooter()

	if histogram != "" {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			header,
			separator,
			content,
			separator,
			histogram,
			footer,
		)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		separator,
		content,
		separator,
		footer,
	)
}

func (m Model) renderInsightsHeader() string {
	title := HeaderStyle.Render("gitree")
	mode := HeaderHighlightStyle.Render(" [Insights]")

	// Show loading indicator in header
	loading := ""
	if m.InsightsLoading() {
		loading = HeaderDimStyle.Render(" " + m.SpinnerFrame() + " loading...")
	}

	repoName := HeaderDimStyle.Render(filepath.Base(m.repoPath))

	spacing := max(m.width-lipgloss.Width(title+mode+loading)-lipgloss.Width(repoName), 1)

	return title + mode + loading + strings.Repeat(" ", spacing) + repoName
}

// hint is one key hint in the footer. Hints with a higher drop value give way
// first when the footer is too narrow; drop 0 is never removed.
type hint struct {
	text string
	drop int
}

var (
	graphHints = []hint{{"[i]nsights", 2}, {"[h]elp", 0}, {"[/]search", 1}, {"[a]uthor", 3}, {"[b]ranch", 3}, {"[t]ag", 3}, {"[r]ange", 4}, {"[c]lear", 1}, {"[q]", 0}}
	matchHints = []hint{{"[n]ext", 0}, {"[N]prev", 1}, {"[/]search", 2}, {"[c]lear", 1}, {"[h]elp", 0}, {"[q]", 0}}
	// The range filters while it changes; Enter only zooms the view to it.
	histogramHints = []hint{{"[←→]move", 1}, {"[[]start", 0}, {"[]]end", 0}, {"[enter]fit", 2}, {"[+/-]zoom", 3}, {"[esc]clear", 1}, {"[tab]back", 0}}
	insightsHints  = []hint{{"[i]graph", 0}, {"[h]elp", 0}, {"[a]uthor", 3}, {"[b]ranch", 3}, {"[t]ag", 3}, {"[r]ange", 4}, {"[c]lear", 1}, {"[q]", 0}}
	searchHints    = []hint{{"[enter]search", 0}, {"[esc]cancel", 0}}
)

// footerLine lays out left and the hints on one line of the given width.
// Hints drop by priority until they fit, then left is cut.
func footerLine(left string, hints []hint, width int) string {
	hints = slices.Clone(hints)
	join := func() string {
		parts := make([]string, len(hints))
		for i, h := range hints {
			parts[i] = h.text
		}
		return strings.Join(parts, " ")
	}
	right := join()
	for lipgloss.Width(left)+2+lipgloss.Width(right) > width {
		worst := -1
		for i, h := range hints {
			if h.drop > 0 && (worst < 0 || h.drop >= hints[worst].drop) {
				worst = i
			}
		}
		if worst < 0 {
			break
		}
		hints = slices.Delete(hints, worst, worst+1)
		right = join()
	}
	left = text.TruncateAnsi(left, max(width-lipgloss.Width(right)-2, 0))
	spacing := max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return FooterStyle.Render(left + strings.Repeat(" ", spacing) + right)
}

func (m Model) renderInsightsFooter() string {
	if m.HistogramFocused() {
		return footerLine(m.histogram.Status(), histogramHints, m.width)
	}
	return footerLine(m.footerStatus(), insightsHints, m.width)
}

func (m Model) renderFooter() string {
	switch {
	case m.SearchInputMode():
		return footerLine("Search: "+m.SearchInputView(), searchHints, m.width)
	case m.HistogramFocused():
		return footerLine(m.histogram.Status(), histogramHints, m.width)
	case m.SearchActive() && m.SearchMatchCount() > 0:
		return footerLine(m.footerStatus(), matchHints, m.width)
	default:
		return footerLine(m.footerStatus(), graphHints, m.width)
	}
}

// footerStatus is the left side of the footer: watch indicator, commit count
// and every active filter, so the graph and insights views report the same
// state.
func (m Model) footerStatus() string {
	watchStatus := "○"
	if m.watching {
		watchStatus = "●"
	}
	parts := []string{fmt.Sprintf("%s %d/%d commits", watchStatus, m.FilteredCommitCount(), m.TotalCommitCount())}

	if m.BranchFilterActive() {
		parts = append(parts, fmt.Sprintf("branch:%d/%d", m.FilteredBranchCount(), m.TotalBranchCount()))
	}
	if m.AuthorFilterActive() {
		parts = append(parts, fmt.Sprintf("author:%d/%d", m.FilteredAuthorCount(), m.TotalAuthorCount()))
	}
	if m.TagFilterActive() {
		parts = append(parts, fmt.Sprintf("tag:%d/%d", m.FilteredTagCount(), m.TotalTagCount()))
	}
	if m.AuthorHighlightActive() {
		parts = append(parts, "highlight:"+m.HighlightedAuthorName())
	}
	if m.TimeFilterActive() {
		parts = append(parts, m.TimeFilterRange())
	}
	if status := m.histogram.Status(); status != "" {
		parts = append(parts, status)
	}
	if m.SearchActive() {
		if n := m.SearchMatchCount(); n > 0 {
			parts = append(parts, fmt.Sprintf("match %d/%d %q", m.SearchCurrentMatch(), n, m.SearchQuery()))
		} else {
			parts = append(parts, fmt.Sprintf("no matches %q", m.SearchQuery()))
		}
	}
	return strings.Join(parts, "  ")
}
