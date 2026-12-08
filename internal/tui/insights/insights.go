package insights

import "github.com/nogo/gitree/internal/domain"

// Page is one screen of the insights view.
type Page int

const (
	PageOverview Page = iota // what the repository is: repository-wide
	PageActivity             // authors, files, heatmap: commits in view
	PagePeople               // contributor flow, rhythm, areas: commits in view
	PageBranches             // branch health and releases: repository-wide
)

var pageNames = []string{"Overview", "Activity", "People", "Branches"}

// PageCount is the number of pages, keyed 1 to PageCount.
const PageCount = 4

// InsightsView holds computed statistics and heatmap data for rendering.
type InsightsView struct {
	page        Page
	authorStats []AuthorStats
	fileStats   []FileStats
	summary     Summary
	calendar    CalendarData
	quarters    []Quarter
	rhythm      Rhythm
	areas       AreaReport
	repo        *RepoData // nil until the repository-wide load finishes
	width       int
	height      int
}

// New creates an empty InsightsView with default values.
func New() InsightsView {
	return InsightsView{}
}

// Recalculate computes all statistics from the provided commits and file changes.
// commits should be pointers for calendar computation.
// fileChanges maps commit hash to the list of file changes in that commit.
func (v *InsightsView) Recalculate(commits []*domain.Commit, fileChanges map[string][]domain.FileChange) {
	// Convert pointer slice to value slice for stats functions
	valueCommits := make([]domain.Commit, len(commits))
	for i, c := range commits {
		if c != nil {
			valueCommits[i] = *c
		}
	}

	// Compute statistics with reasonable defaults for topN
	const topAuthors = 10
	const topFiles = 10

	v.authorStats = ComputeAuthorStats(valueCommits, topAuthors)
	v.fileStats = ComputeFileStats(fileChanges, topFiles)
	v.summary = ComputeSummary(valueCommits, v.authorStats, v.fileStats)
	v.calendar = ComputeCalendarData(commits, WeekStartMonday)
	v.quarters = ComputeQuarters(valueCommits)
	v.rhythm = ComputeRhythm(valueCommits)
	v.areas = ComputeAreas(valueCommits)
}

// SetRepoData installs the repository-wide insights.
func (v *InsightsView) SetRepoData(d RepoData) {
	v.repo = &d
}

// SetPage shows page p; an unknown page is ignored.
func (v *InsightsView) SetPage(p Page) {
	if p >= 0 && int(p) < PageCount {
		v.page = p
	}
}

// Page returns the page shown.
func (v *InsightsView) Page() Page {
	return v.page
}

// SetSize stores the available dimensions for rendering.
func (v *InsightsView) SetSize(width, height int) {
	v.width = width
	v.height = height
}

// AuthorStats returns the computed author statistics.
func (v *InsightsView) AuthorStats() []AuthorStats {
	return v.authorStats
}

// FileStats returns the computed file statistics.
func (v *InsightsView) FileStats() []FileStats {
	return v.fileStats
}

// Summary returns the computed repository summary.
func (v *InsightsView) Summary() Summary {
	return v.summary
}

// Calendar returns the computed calendar heatmap data.
func (v *InsightsView) Calendar() CalendarData {
	return v.calendar
}

// Width returns the stored width dimension.
func (v *InsightsView) Width() int {
	return v.width
}

// Height returns the stored height dimension.
func (v *InsightsView) Height() int {
	return v.height
}
