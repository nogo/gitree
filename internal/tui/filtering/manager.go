package filtering

import (
	"strings"

	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/filter"
	"github.com/nogo/gitree/internal/tui/query"
	"github.com/nogo/gitree/internal/tui/text"
)

// Manager holds the active query's filters and the author highlight, and
// applies them to the repository.
type Manager struct {
	query           query.Query // filters only; search text lives in search.Search
	authorHighlight filter.AuthorHighlight
	snap            *Snapshot
}

// Result contains the output of applying all filters
type Result struct {
	Commits    []domain.Commit
	IsFiltered bool
}

// New creates a new FilterManager for the given repository
func New(repo *domain.Repository) *Manager {
	return &Manager{
		authorHighlight: filter.NewAuthorHighlight(repo.Commits),
		snap:            NewSnapshot(repo),
	}
}

// UpdateRepo updates the filter manager when the repository changes
func (m *Manager) UpdateRepo(repo *domain.Repository) {
	m.snap = NewSnapshot(repo)
	m.authorHighlight.UpdateAuthors(repo.Commits)
}

// Snapshot returns the repository the filters run on. It is safe to use
// from a background command while the manager moves on to a newer one.
func (m *Manager) Snapshot() *Snapshot {
	return m.snap
}

// SetQuery replaces the filters with the qualifiers of q.
func (m *Manager) SetQuery(q query.Query) {
	m.query = q.Filters()
}

// Query returns the active filters.
func (m *Manager) Query() query.Query {
	return m.query
}

// ApplyFilters applies the active filters.
func (m *Manager) ApplyFilters() Result {
	return m.snap.Apply(m.query)
}

// Reset clears all filters and the highlight.
func (m *Manager) Reset() {
	m.query = query.Query{}
	m.authorHighlight.Reset()
}

// AuthorHighlight returns a pointer to the author highlight for UI updates
func (m *Manager) AuthorHighlight() *filter.AuthorHighlight {
	return &m.authorHighlight
}

// HighlightedEmails returns the emails of the highlighted author
func (m *Manager) HighlightedEmails() []string {
	return m.authorHighlight.HighlightedEmails()
}

// AuthorHighlightActive returns whether an author is highlighted
func (m *Manager) AuthorHighlightActive() bool {
	return m.authorHighlight.IsActive()
}

// HighlightedAuthorName returns the name of the highlighted author
func (m *Manager) HighlightedAuthorName() string {
	return m.authorHighlight.HighlightedName()
}

func lower(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = strings.ToLower(v)
	}
	return out
}

// containsAny reports whether s contains one of the lowercase parts,
// ignoring case.
func containsAny(s string, parts []string) bool {
	for _, p := range parts {
		if text.ContainsFold(s, p) {
			return true
		}
	}
	return false
}

func anyContains(values, parts []string) bool {
	for _, v := range values {
		if containsAny(v, parts) {
			return true
		}
	}
	return false
}
