package insights

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

var (
	tabStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	labelStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	mergedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	staleStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	barStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("62"))
)

// renderTabs is the page line; it doubles as the hint for the 1-4 keys.
func (v InsightsView) renderTabs() string {
	parts := make([]string, len(pageNames))
	for i, name := range pageNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if Page(i) == v.page {
			parts[i] = SectionTitleStyle.Render(label)
		} else {
			parts[i] = tabStyle.Render(label)
		}
	}
	return strings.Join(parts, "   ")
}

// renderPage renders the current page below the tab line and a gap.
func (v InsightsView) renderPage() string {
	height := max(v.height-2, 1)
	var body string
	switch v.page {
	case PageActivity:
		body = v.renderActivity(height)
	case PagePeople:
		body = v.renderPeople(height)
	case PageOverview:
		body = v.withRepo(v.renderOverview, height)
	case PageBranches:
		body = v.withRepo(v.renderBranches, height)
	}
	return "\n" + body
}

func (v InsightsView) withRepo(render func(RepoData, int) string, height int) string {
	if v.repo == nil {
		return labelStyle.Render("Reading the repository…")
	}
	return render(*v.repo, height)
}

// split lays out two panels side by side when the view is wide enough,
// else stacked with the first one getting topShare of the height.
func (v InsightsView) split(left, right func(width, height int) string, height int, topShare float64) string {
	if v.width >= wideLayoutMinWidth {
		lw := v.width*45/100 - 2
		rw := v.width - lw - 3
		sep := strings.TrimSuffix(strings.Repeat(lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render("│")+"\n", height), "\n")
		box := func(s string, w int) string {
			return lipgloss.NewStyle().Width(w).Height(height).MaxHeight(height).Render(s)
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, box(left(lw, height), lw), " "+sep+" ", box(right(rw, height), rw))
	}
	top := max(int(float64(height)*topShare), 3)
	bottom := height - top - 1
	if bottom < 3 {
		return left(v.width, height)
	}
	box := func(s string, h int) string { return lipgloss.NewStyle().Height(h).MaxHeight(h).Render(s) }
	return lipgloss.JoinVertical(lipgloss.Left, box(left(v.width, top), top), "", right(v.width, bottom))
}

// rows joins a title and lines, cut to height.
func rows(title string, lines []string, height int) string {
	out := append([]string{SectionTitleStyle.Render(title)}, lines...)
	return strings.Join(out[:min(len(out), max(height, 1))], "\n")
}

// --- Overview ---

func (v InsightsView) renderOverview(d RepoData, height int) string {
	o := d.Overview
	card := func(width, height int) string {
		field := func(label, value string) string {
			return labelStyle.Render(text.PadRight(label, 12)) + text.Fit(value, max(width-12, 1))
		}
		lines := []string{
			field("Age", ago(d.Now, o.FirstCommit)+" · since "+o.FirstCommit.Format("Jan 2 2006")),
			field("Last commit", ago(d.Now, o.LastCommit)+" ago by "+o.LastAuthor),
			field("History", fmt.Sprintf("%s · %s · %s", text.Count(o.Commits, "commit", "commits"),
				text.Count(o.Authors, "author", "authors"), text.Count(o.Tags, "tag", "tags"))),
			field("Branches", fmt.Sprintf("%d local · %d remote", o.LocalBranches, o.Remotes)),
			field("HEAD", o.HEAD),
		}
		if o.TreeErr != nil {
			lines = append(lines, field("Files", "can't read HEAD: "+o.TreeErr.Error()))
		} else {
			lines = append(lines,
				field("Files", text.Count(o.Tree.Files, "file", "files")+" at HEAD"),
				field("README", orNone(o.Tree.Readme)),
				field("CODEOWNERS", orNone(o.Tree.CodeOwners)))
		}
		return rows("Repository", lines, height)
	}
	files := func(width, height int) string {
		langHeight := (height - 1) / 2
		return rows("Languages (files)", countLines(o.Tree.Languages, width), langHeight) + "\n\n" +
			rows("Top-level directories (files)", countLines(o.Tree.Dirs, width), height-langHeight-1)
	}
	return v.split(card, files, height, 0.45)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// countLines renders counts as name, number and a bar scaled to the largest.
func countLines(counts []domain.Count, width int) []string {
	if len(counts) == 0 {
		return []string{labelStyle.Render("none")}
	}
	nameWidth := min(20, max(width/3, 8))
	barWidth := max(width-nameWidth-8, 1)
	top := counts[0].N
	lines := make([]string, 0, len(counts))
	for _, c := range counts {
		bar := strings.Repeat("■", max(c.N*barWidth/max(top, 1), 1))
		lines = append(lines, text.Fit(c.Name, nameWidth)+CountStyle.Render(fmt.Sprintf("%6d ", c.N))+barStyle.Render(bar))
	}
	return lines
}

// --- People ---

func (v InsightsView) renderPeople(height int) string {
	left := func(width, height int) string {
		quarterHeight := min(len(v.quarters)+1, (height-1)/2)
		return rows("Contributors per quarter", v.quarterLines(), quarterHeight) + "\n\n" +
			rows("Areas (subject prefix)", v.areaLines(width), height-quarterHeight-1)
	}
	right := func(width, height int) string {
		return rows("Rhythm (committer's local time)", rhythmLines(v.rhythm, width), height)
	}
	return v.split(left, right, height, 0.6)
}

func (v InsightsView) quarterLines() []string {
	if len(v.quarters) == 0 {
		return []string{labelStyle.Render("no commits")}
	}
	lines := make([]string, len(v.quarters))
	for i, q := range v.quarters {
		lines[i] = fmt.Sprintf("%d Q%d  %s  %s  %s", q.Year, q.Q,
			NameStyle.Render(fmt.Sprintf("%4d active", q.Active)),
			PercentStyle.Render(fmt.Sprintf("+%-3d new", q.New)),
			CountStyle.Render(fmt.Sprintf("-%d gone", q.Gone)))
	}
	return lines
}

func (v InsightsView) areaLines(width int) []string {
	a := v.areas
	if a.Total == 0 {
		return []string{labelStyle.Render("no commits")}
	}
	lines := []string{labelStyle.Render(fmt.Sprintf("%d%% of subjects start with an area:", a.Prefixed*100/a.Total))}
	for _, r := range a.Rows {
		lines = append(lines, CountStyle.Render(fmt.Sprintf("%5d ", r.Commits))+
			text.Fit(r.Name, max(width-22, 8))+labelStyle.Render(" last "+r.Last.Format("Jan 2 06")))
	}
	return lines
}

// rhythmLines renders weekdays by hours, two columns per hour when it fits.
func rhythmLines(r Rhythm, width int) []string {
	cell := 1
	if width >= 4+48 {
		cell = 2
	}
	peak := 0
	for _, day := range r {
		for _, n := range day {
			peak = max(peak, n)
		}
	}
	var header strings.Builder
	header.WriteString("    ")
	for h := 0; h < 24; h += 6 {
		header.WriteString(text.PadRight(fmt.Sprint(h), 6*cell))
	}
	lines := []string{labelStyle.Render(header.String())}
	for d, day := range r {
		var b strings.Builder
		b.WriteString(labelStyle.Render(weekdayLabels[d][:2] + "  "))
		for _, n := range day {
			level := 0
			if n > 0 {
				level = max(1, (n*4+peak-1)/max(peak, 1)) // 1-4, rounded up
			}
			b.WriteString(HeatStyles[level].Render(strings.Repeat(cellChar(level), cell)))
		}
		lines = append(lines, b.String())
	}
	return lines
}

// --- Branches ---

func (v InsightsView) renderBranches(d RepoData, height int) string {
	left := func(width, height int) string {
		return rows(branchTitle(d.Branches), branchLines(d.Branches, d.Now, width), height)
	}
	right := func(width, height int) string {
		return rows("Releases", releaseLines(d.Releases, d.Branches.Base, width), height)
	}
	return v.split(left, right, height, 0.6)
}

func branchTitle(r BranchReport) string {
	if r.Base == "" {
		return "Branches"
	}
	return "Branches vs " + r.Base
}

func branchLines(r BranchReport, now time.Time, width int) []string {
	lines := []string{labelStyle.Render(fmt.Sprintf("%d local · %d remote · %d merged · %d stale (90d+)",
		r.Local, r.Remote, r.Merged, r.Stale))}
	if r.Base == "" {
		return append(lines, labelStyle.Render("No main, master or checked-out branch to compare with."))
	}
	nameWidth := max(width-30, 10)
	for _, b := range r.Rows {
		state := ""
		switch {
		case b.Merged:
			state = mergedStyle.Render("merged")
		case b.Stale:
			state = staleStyle.Render("stale")
		}
		name := text.Fit(b.Name, nameWidth)
		if b.Merged {
			name = mergedStyle.Render(name)
		}
		lines = append(lines, name+PercentStyle.Render(fmt.Sprintf(" ↑%-4d", b.Ahead))+
			CountStyle.Render(fmt.Sprintf("↓%-5d", b.Behind))+text.PadLeft(ago(now, b.LastCommit), 6)+"  "+state)
	}
	return lines
}

func releaseLines(r ReleaseReport, base string, width int) []string {
	if len(r.Rows) == 0 {
		return []string{labelStyle.Render("no tags")}
	}
	var lines []string
	if r.Since != "" {
		lines = append(lines, labelStyle.Render(fmt.Sprintf("%s on %s since %s",
			text.Count(r.Unreleased, "commit", "commits"), base, r.Since)))
	}
	tagWidth := min(24, max(width-44, 8))
	for _, rel := range r.Rows {
		gap := ""
		if rel.Gap > 0 {
			gap = "after " + days(rel.Gap)
		}
		lines = append(lines, text.Fit(rel.Tag, tagWidth)+CountStyle.Render(" "+text.PadLeft(rel.Date.Format("Jan 2 2006"), 11))+
			PercentStyle.Render(fmt.Sprintf(" %6d", rel.Commits))+CountStyle.Render(" commits ")+labelStyle.Render(gap))
	}
	return lines
}

// ago is a short duration from t to now: 5d, 3w, 4mo, 2y.
func ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 24*time.Hour:
		return "<1d"
	case d < 14*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dw", int(d.Hours()/24/7))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy", int(d.Hours()/24/365))
}

func days(d time.Duration) string {
	if d < 24*time.Hour {
		return "<1 day"
	}
	return text.Count(int(d.Hours()/24), "day", "days")
}
