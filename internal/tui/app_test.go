package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

// nopReader satisfies domain.GitReader for tests that never load anything.
type nopReader struct{}

func (nopReader) LoadRepository(string) (*domain.Repository, error)         { return nil, nil }
func (nopReader) LoadCommits(string, int) ([]domain.Commit, error)          { return nil, nil }
func (nopReader) LoadBranches(string) ([]domain.Branch, error)              { return nil, nil }
func (nopReader) LoadFileDiff(string, string, string) (string, bool, error) { return "", false, nil }
func (nopReader) LoadFileChanges(string, string) ([]domain.FileChange, error) {
	return nil, nil
}
func (nopReader) LoadFileChangesFor(string, []string) (map[string][]domain.FileChange, error) {
	return nil, nil
}
func (nopReader) LoadTreeSummary(string) (domain.TreeSummary, error) {
	return domain.TreeSummary{}, nil
}

func newTestModel() Model {
	day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	repo := &domain.Repository{
		Commits: []domain.Commit{
			{Hash: "b2", ShortHash: "b2", Author: "Bob", Email: "bob@example.com", Date: day, Message: "second", Parents: []string{"a1"}, Tags: []string{"v1"}},
			{Hash: "a1", ShortHash: "a1", Author: "Alice", Email: "alice@example.com", Date: day, Message: "first"},
		},
		Branches: []domain.Branch{{Name: "main", HeadHash: "b2"}, {Name: "dev", HeadHash: "a1"}},
	}
	m := NewModel(repo, "", nil, nopReader{})
	return send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
}

func send(m Model, msgs ...tea.Msg) Model {
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEsc}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func TestOverlay_KeyOpensItAndEscClosesIt(t *testing.T) {
	tests := []struct{ key, title string }{
		{"A", "Highlight Author"},
		{"?", "Keyboard Shortcuts"},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			m := send(newTestModel(), key(tc.key))
			if !strings.Contains(m.View().Content, tc.title) {
				t.Fatalf("after %q view lacks %q", tc.key, tc.title)
			}
			m = send(m, key("esc"))
			if strings.Contains(m.View().Content, tc.title) {
				t.Errorf("after esc view still shows %q", tc.title)
			}
		})
	}
}

func TestOverlay_SwallowsKeysMeantForTheList(t *testing.T) {
	m := send(newTestModel(), key("A"))
	next, cmd := m.Update(key("q"))
	if cmd != nil {
		t.Error("q inside an overlay returned a command (quit?)")
	}
	if !strings.Contains(next.(Model).View().Content, "Highlight Author") {
		t.Error("q closed the overlay")
	}
}

// typeLine opens the query line, replaces its text with line and presses
// Enter.
func typeLine(m Model, line string) Model {
	m = send(m, key("/"))
	m.bar.Open("", "")
	m = send(m, key(line), key("enter"))
	return m
}

func TestQueryLine_FiltersAndShowsTheQueryInTheFooter(t *testing.T) {
	m := typeLine(newTestModel(), "#dev")
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("commits shown = %d, want 1", got)
	}
	if !strings.Contains(text.Strip(m.View().Content), "branch:dev") {
		t.Error("footer lacks the long form branch:dev")
	}
}

func TestQueryLine_KeysPrefillAQualifierAndTabCompletes(t *testing.T) {
	m := send(newTestModel(), key("a"), key("ali"), key("tab"), key("enter"))
	if got := m.filters.Query().String(); got != "author:Alice" {
		t.Errorf("query = %q, want author:Alice", got)
	}
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("commits shown = %d, want 1", got)
	}
}

func TestQueryLine_ReopensWithTheActiveQuery(t *testing.T) {
	m := typeLine(newTestModel(), "@bob first")
	m = send(m, key("/"))
	if got := m.bar.Value(); got != "author:bob first" {
		t.Errorf("reopened line = %q, want %q", got, "author:bob first")
	}
}

func TestQueryLine_BadDateKeepsTheLineOpen(t *testing.T) {
	m := typeLine(newTestModel(), "date:2026-13")
	if !m.bar.IsOpen() || m.bar.Err() == nil {
		t.Fatal("line closed on a date it can't read")
	}
	if m.filters.Query().IsFiltered() {
		t.Error("a broken query was applied")
	}
}

func TestQueryLine_FreeTextJumpsAndDoesNotFilter(t *testing.T) {
	m := typeLine(newTestModel(), "first")
	if got := m.list.CommitCount(); got != 2 {
		t.Errorf("commits shown = %d, want both", got)
	}
	if c := m.list.SelectedCommit(); c == nil || c.Hash != "a1" {
		t.Errorf("cursor on %v, want the match a1", c)
	}
	if !strings.Contains(text.Strip(m.View().Content), "─ first · 1/1") {
		t.Error("result panel missing")
	}
	m = send(m, key("esc"))
	if m.search.IsActive() {
		t.Error("esc kept the search")
	}
}

func TestTimeline_RangeIsWrittenIntoTheQueryAndKeptOnLeave(t *testing.T) {
	m := send(newTestModel(), key("tab"), key(" "), key("esc"))
	if m.histogram.IsFocused() {
		t.Fatal("esc did not leave the timeline")
	}
	d := m.filters.Query().Date
	if d == nil {
		t.Fatal("range not in the query")
	}
	if d.Raw != "2026-01-01..2026-01-01" {
		t.Errorf("date = %q, want the picked day", d.Raw)
	}
}

func TestQ_ClosesTheExpandedCommitInsteadOfQuitting(t *testing.T) {
	m := send(newTestModel(), key("enter"))
	if !m.list.IsExpanded() {
		t.Fatal("enter did not expand")
	}
	next, cmd := m.Update(key("q"))
	if cmd != nil {
		t.Error("q in an expanded commit returned a command (quit?)")
	}
	if next.(Model).list.IsExpanded() {
		t.Error("q did not close the expanded commit")
	}
}

func TestHighlightOverlay_EnterHighlightsAuthor(t *testing.T) {
	m := send(newTestModel(), key("A"), key("j"), key("enter"))
	if !m.filters.AuthorHighlightActive() {
		t.Fatal("no author highlighted")
	}
	if strings.Contains(m.View().Content, "Highlight Author") {
		t.Error("overlay still open after enter")
	}
}

// A modal state (overlay, search input, histogram focus) takes user input,
// but app messages must still arrive: a dropped RepoChangedMsg stops the
// watcher for the rest of the session.
func TestModalState_RepoChangeStillReloadsAndRearmsWatcher(t *testing.T) {
	modes := map[string][]tea.Msg{
		"overlay":         {key("A")},
		"query line":      {key("/")},
		"histogram focus": {tea.KeyPressMsg{Code: tea.KeyTab}},
	}
	for name, enter := range modes {
		t.Run(name, func(t *testing.T) {
			m := send(newTestModel(), enter...)
			if m.overlay == noOverlay && !m.bar.IsOpen() && !m.histogram.IsFocused() {
				t.Fatal("setup did not enter the modal state")
			}
			if _, cmd := m.Update(RepoChangedMsg{}); cmd == nil {
				t.Error("RepoChangedMsg returned no command; watcher is not re-armed")
			}
		})
	}
}

func TestOverlay_ResizeReachesTheModel(t *testing.T) {
	m := send(newTestModel(), key("A"), tea.WindowSizeMsg{Width: 90, Height: 30})
	if m.width != 90 || m.height != 30 {
		t.Errorf("size = %dx%d, want 90x30", m.width, m.height)
	}
}

func TestOverlay_MouseDoesNotScrollTheListBehind(t *testing.T) {
	m := send(newTestModel(), key("A"),
		tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if c := m.list.SelectedCommit(); c == nil || c.Hash != "b2" {
		t.Errorf("selected commit moved behind the overlay: %v", c)
	}
}

func TestClear_EmptiesTheQueryAndTheHintShowsDuringASearch(t *testing.T) {
	m := typeLine(newTestModel(), "#dev first")
	if !strings.Contains(m.View().Content, "[c]lear all") {
		t.Error("no [c]lear all hint while a search is active")
	}
	m = send(m, key("c"))
	if q := m.currentQuery(); q.IsFiltered() || len(q.Text) > 0 {
		t.Errorf("query after c = %q, want empty", q.String())
	}
	if got := m.list.CommitCount(); got != 2 {
		t.Errorf("commits shown = %d, want all", got)
	}
}

func TestQueryLine_CtrlUThenEnterClearsTheQuery(t *testing.T) {
	m := typeLine(newTestModel(), "#dev first")
	m = send(m, key("/"), tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, key("enter"))
	if q := m.currentQuery(); q.IsFiltered() || len(q.Text) > 0 {
		t.Errorf("query after ctrl+u enter = %q, want empty", q.String())
	}
}

// liveTick fires the pause timer of the query line and feeds the background
// result back, as the runtime would.
func liveTick(t *testing.T, m Model) Model {
	t.Helper()
	next, cmd := m.Update(liveTickMsg{seq: m.liveSeq})
	m = next.(Model)
	for _, msg := range runAll(cmd) {
		if r, ok := msg.(liveResultMsg); ok {
			m = send(m, r)
		}
	}
	return m
}

// runAll runs cmd and the commands of any batch it returns, except timers.
func runAll(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, runAll(c)...)
	}
	return out
}

func TestLiveFilter_FiltersWhileTheLineIsOpen(t *testing.T) {
	m := send(newTestModel(), key("/"), key("#dev"))
	if got := m.list.CommitCount(); got != 2 {
		t.Fatalf("filtered before the pause: %d commits", got)
	}
	m = liveTick(t, m)
	if !m.bar.IsOpen() {
		t.Fatal("live filtering closed the line")
	}
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("commits shown = %d, want 1", got)
	}
	if !strings.Contains(text.Strip(m.View().Content), "1 commit ") {
		t.Error("query line lacks the live count")
	}
}

func TestLiveFilter_DropsAStaleTickAndResult(t *testing.T) {
	m := send(newTestModel(), key("/"), key("#dev"))
	old := m.liveSeq
	next, cmd := m.Update(liveTickMsg{seq: old})
	m = next.(Model)
	m = send(m, key(" "), key("@bob")) // typing goes on while it runs
	for _, msg := range runAll(cmd) {
		if r, ok := msg.(liveResultMsg); ok {
			m = send(m, r)
		}
	}
	if got := m.list.CommitCount(); got != 2 {
		t.Errorf("a stale result was shown: %d commits", got)
	}
	if _, cmd := m.Update(liveTickMsg{seq: old}); cmd != nil {
		t.Error("a stale tick started a filter")
	}
}

func TestLiveFilter_EscRestoresTheQueryFromBefore(t *testing.T) {
	m := typeLine(newTestModel(), "@alice")
	m = send(m, key("/"), tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, key("#main"))
	m = liveTick(t, m)
	if got := m.filters.Query().String(); got != "branch:main" {
		t.Fatalf("live query = %q", got)
	}
	m = send(m, key("esc"))
	if got := m.filters.Query().String(); got != "author:alice" {
		t.Errorf("after esc query = %q, want author:alice", got)
	}
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("after esc commits = %d, want 1", got)
	}
}

func TestLiveFilter_UnreadableLineKeepsTheLastResult(t *testing.T) {
	m := send(newTestModel(), key("/"), key("#dev"))
	m = liveTick(t, m)
	m = send(m, key(" ~2026-1"))
	m = liveTick(t, m)
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("commits = %d, want the #dev result kept", got)
	}
}

func TestInsights_NumberKeysSwitchPages(t *testing.T) {
	m := send(newTestModel(), key("i"))
	m = send(m, m.loadRepoInsights()(), m.loadInsights(m.insightsSeq)())
	tests := []struct{ key, want string }{
		{"1", "Repository"},
		{"2", "Top Authors"},
		{"3", "Contributors per quarter"},
		{"4", "Branches vs main"},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			m = send(m, key(tc.key))
			if view := text.Strip(m.View().Content); !strings.Contains(view, tc.want) {
				t.Errorf("page %s: missing %q in\n%s", tc.key, tc.want, view)
			}
		})
	}
}

func TestInsights_RepoDataForAnOlderLoadIsDropped(t *testing.T) {
	m := send(newTestModel(), key("i"), key("1"))
	stale := m.loadRepoInsights()()
	m = send(m, RepoLoadedMsg{Repo: &domain.Repository{}})
	m = send(m, stale)
	if view := text.Strip(m.View().Content); strings.Contains(view, "Age ") {
		t.Errorf("an older repository's overview was shown:\n%s", view)
	}
}

func TestTimeline_FooterNamesTheEndSpaceSetsNext(t *testing.T) {
	m := send(newTestModel(), key("tab"))
	for _, want := range []string{"[space]start/end", "[space]end", "[space]start/end"} {
		if footer := text.Strip(m.View().Content); !strings.Contains(footer, want) {
			t.Fatalf("footer lacks %s", want)
		}
		m = send(m, key(" "))
	}
}
