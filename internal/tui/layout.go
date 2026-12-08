package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/nogo/gitree/internal/tui/query"
	"github.com/nogo/gitree/internal/tui/text"
)

func (m Model) renderLayout() string {
	header := m.renderHeader()
	separator := m.renderSeparator()
	columnHeaders := m.renderColumnHeaders()
	content := m.withSuggestions(m.renderContent())
	parts := []string{header, separator, columnHeaders, content}
	if results := m.renderResults(); results != "" {
		parts = append(parts, results)
	}
	parts = append(parts, separator)
	if histogram := m.renderHistogram(); histogram != "" {
		parts = append(parts, histogram)
	}
	parts = append(parts, m.renderFooter())
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

// maxResultRows bounds the search result panel under the graph.
const maxResultRows = 5

// resultsHeight is the rows the search result panel takes: a title and up
// to maxResultRows matches. Zero without search text.
func (m Model) resultsHeight() int {
	if !m.search.IsActive() || m.showInsights {
		return 0
	}
	return 1 + min(m.search.MatchCount(), maxResultRows)
}

// renderResults lists the matches around the current one, so the next
// target is visible before n jumps to it.
func (m Model) renderResults() string {
	if m.resultsHeight() == 0 {
		return ""
	}
	n := m.search.MatchCount()
	count := " · no matches"
	if n > 0 {
		count = fmt.Sprintf(" · %d/%d", m.search.CurrentMatch()+1, n)
	}
	title := SeparatorStyle.Render("─ ") + query.Highlight(m.search.Query()) + ResultStyle.Render(count)
	if f := m.filters.Query(); f.IsFiltered() {
		title += ResultStyle.Render(" in ") + query.Highlight(f.String())
	}
	title = text.TruncateAnsi(title+" ", m.width)
	lines := []string{title + SeparatorStyle.Render(strings.Repeat("─", max(m.width-text.Width(title), 0)))}

	commits := m.list.Commits()
	matches := m.search.Matches()
	cur := m.search.CurrentMatch()
	first := min(max(cur-maxResultRows/2, 0), max(n-maxResultRows, 0))
	numWidth := len(fmt.Sprint(n))
	for i := first; i < min(first+maxResultRows, n); i++ {
		c := commits[matches[i]]
		marker := "  "
		style := ResultStyle
		if i == cur {
			marker = "▶ "
			style = ResultCurrentStyle
		}
		date := c.Date.Format("Jan 02 '06")
		head := fmt.Sprintf("%s%*d  %s  ", marker, numWidth, i+1, c.ShortHash)
		msgWidth := max(m.width-text.Width(head)-len(date)-2, 0)
		lines = append(lines, style.Render(head+text.Fit(c.Message, msgWidth)+"  "+date))
	}
	return strings.Join(lines, "\n")
}

// withSuggestions draws the query line's suggestions, or its error, over
// the bottom rows of content, so the graph doesn't jump while typing.
func (m Model) withSuggestions(content string) string {
	if !m.bar.IsOpen() {
		return content
	}
	// Capped like the overlays: suggestions are short, the graph stays visible.
	boxWidth := min(m.width, 60)
	var rows []string
	if err := m.bar.Err(); err != nil {
		rows = append(rows, ErrorStyle.Render(text.Fit(" "+err.Error(), m.width)))
	}
	suggestions, picked, first, total := m.bar.Suggestions()
	for i, s := range suggestions {
		line := "   " + s.Token
		style := SuggestionStyle
		if i == picked {
			line = " ▶ " + s.Token
			style = SuggestionPickedStyle
		}
		if s.Detail != "" {
			line += "  " + s.Detail
		}
		rows = append(rows, style.Render(text.Fit(line, boxWidth)))
	}
	if total > len(suggestions) {
		more := fmt.Sprintf("   %d–%d of %d  ↑↓ PgUp/PgDn", first+1, first+len(suggestions), total)
		rows = append(rows, SuggestionMoreStyle.Render(text.Fit(more, boxWidth)))
	}
	if len(rows) == 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	start := max(len(lines)-len(rows), 0)
	copy(lines[start:], rows)
	return strings.Join(lines, "\n")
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
	matchHints = []hint{{"[n]ext", 0}, {"[N]prev", 1}, {"[esc]close search", 1}, {"[/]query", 2}, {"[c]lear all", 1}, {"[?]help", 0}, {"[q]", 0}}
	barHints   = []hint{{"[tab]complete", 0}, {"[↑↓]pick", 2}, {"[enter]apply", 0}, {"[esc]cancel", 1}, {"[ctrl+w]delete word", 3}, {"[ctrl+u]clear line", 2}}
)

// timelineHints say what Space does: both ends, or the end it sets next
// while one is set. The range filters while it
// changes; leaving keeps it.
func (m Model) timelineHints() []hint {
	space := hint{"[space]start/end", 0}
	if m.histogram.IsMarking() {
		space = hint{"[space]end", 0}
	}
	return []hint{{"[←→]move", 1}, space, {"[x]clear", 1}, {"[+/-]zoom", 3}, {"[H/L]pan", 4}, {"[enter]back", 0}}
}

// viewHints are the hints of the graph or insights view. view is the key
// that switches to the other one.
func (m Model) viewHints(view hint) []hint {
	timeline := hint{"[r]hide timeline", 4}
	if !m.histogram.IsVisible() {
		timeline = hint{"[r]show timeline", 4}
	}
	hints := []hint{{"[/]query", 0}}
	if m.histogram.IsVisible() {
		hints = append(hints, hint{"[tab]timeline", 1})
	}
	return append(hints, view, hint{"[a]uthor", 3}, hint{"[b]ranch", 3}, hint{"[t]ag", 3}, timeline, hint{"[c]lear all", 1}, hint{"[?]help", 0}, hint{"[q]", 0})
}

// footerLine lays out left and the hints on one line of the given width.
// left must be styled by the caller; dim plain text with FooterStyle.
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
	// left carries its own colours (the query); a style around the whole
	// line would be reset by them halfway.
	return left + FooterStyle.Render(strings.Repeat(" ", spacing)+right)
}

func (m Model) renderInsightsFooter() string {
	switch {
	case m.bar.IsOpen():
		return footerLine(m.barStatus(), barHints, m.width)
	case m.HistogramFocused():
		return footerLine(m.timelineStatus(), m.timelineHints(), m.width)
	}
	return footerLine(m.footerStatus(), m.viewHints(hint{"[i]graph", 0}), m.width)
}

func (m Model) renderFooter() string {
	switch {
	case m.bar.IsOpen():
		return footerLine(m.barStatus(), barHints, m.width)
	case m.HistogramFocused():
		return footerLine(m.timelineStatus(), m.timelineHints(), m.width)
	case m.search.IsActive():
		return footerLine(m.footerStatus(), matchHints, m.width)
	default:
		return footerLine(m.footerStatus(), m.viewHints(hint{"[i]nsights", 2}), m.width)
	}
}

// timelineStatus is the footer's left side while the timeline has focus:
// the range as the query holds it, then the bar under the cursor.
func (m Model) timelineStatus() string {
	status := FooterStyle.Render(m.histogram.Status())
	if d := m.filters.Query().Date; d != nil {
		status = query.Highlight("date:"+d.Raw) + FooterStyle.Render(" = "+d.Span()+" · ") + status
	}
	return status
}

// barStatus is the query line and, beside it, what the live filter shows:
// a spinner while it runs, else the commits and matches in view.
func (m Model) barStatus() string {
	status := text.Count(m.FilteredCommitCount(), "commit", "commits")
	if m.search.IsActive() {
		status += " · " + text.Count(m.search.MatchCount(), "match", "matches")
	}
	if m.filtering {
		status = m.SpinnerFrame() + " filtering"
	}
	return m.bar.View() + FooterStyle.Render("   "+status)
}

// footerStatus is the left side of the footer: watch indicator, commit count
// and the active query in long form, so the graph and insights views report
// the same state.
func (m Model) footerStatus() string {
	watchStatus := "○"
	if m.watching {
		watchStatus = "●"
	}
	dim := FooterStyle.Render
	parts := []string{dim(fmt.Sprintf("%s %d/%d commits", watchStatus, m.FilteredCommitCount(), m.TotalCommitCount()))}
	if m.insightsLoading {
		parts = append(parts, dim(m.SpinnerFrame()+" insights"))
	}

	if f := m.filters.Query(); f.IsFiltered() {
		parts = append(parts, query.Highlight(f.String()))
	}
	if m.AuthorHighlightActive() {
		parts = append(parts, dim("highlight:"+m.HighlightedAuthorName()))
	}
	if status := m.histogram.Status(); status != "" {
		parts = append(parts, dim(status))
	}
	if m.search.IsActive() {
		if n := m.search.MatchCount(); n > 0 {
			parts = append(parts, dim(fmt.Sprintf("match %d/%d ", m.search.CurrentMatch()+1, n))+query.Highlight(m.search.Query()))
		} else {
			parts = append(parts, dim("no matches ")+query.Highlight(m.search.Query()))
		}
	}
	return strings.Join(parts, dim("  "))
}
