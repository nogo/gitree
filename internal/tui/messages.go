package tui

import (
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/filtering"
	"github.com/nogo/gitree/internal/tui/insights"
	"github.com/nogo/gitree/internal/tui/query"
)

// RepoChangedMsg signals the repository has changed
type RepoChangedMsg struct{}

// RepoLoadedMsg carries refreshed repository data
type RepoLoadedMsg struct {
	Repo *domain.Repository
	Err  error
}

// DiffLoadedMsg carries loaded diff content for a file
type DiffLoadedMsg struct {
	FilePath  string
	Diff      string
	IsBinary  bool
	FileIndex int
	Err       error
}

// ExpandedFilesLoadedMsg carries loaded file changes for expanded commit
type ExpandedFilesLoadedMsg struct {
	Files []domain.FileChange
	Err   error
}

// InsightsLoadedMsg carries computed insights data
type InsightsLoadedMsg struct {
	Seq         int // which load this is; only the newest is shown
	Commits     []*domain.Commit
	FileChanges map[string][]domain.FileChange
}

// RepoInsightsLoadedMsg carries the repository-wide insights for Repo.
type RepoInsightsLoadedMsg struct {
	Repo *domain.Repository // the load it was computed from; an older one is dropped
	Data insights.RepoData
}

// SpinnerTickMsg triggers spinner animation update
type SpinnerTickMsg struct{}

// liveTickMsg fires after a pause in typing in the query line.
type liveTickMsg struct{ seq int }

// liveResultMsg carries a query applied in the background while typing.
type liveResultMsg struct {
	seq     int
	q       query.Query
	result  filtering.Result
	matches []int
}
