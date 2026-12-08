package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nogo/gitree/internal/domain"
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

func key(s string) tea.KeyMsg {
	switch s {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestOverlay_KeyOpensItAndEscClosesIt(t *testing.T) {
	tests := []struct{ key, title string }{
		{"b", "Filter branches"},
		{"a", "Filter authors"},
		{"A", "Highlight Author"},
		{"t", "Filter tags"},
		{"h", "Keyboard Shortcuts"},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			m := send(newTestModel(), key(tc.key))
			if !strings.Contains(m.View(), tc.title) {
				t.Fatalf("after %q view lacks %q", tc.key, tc.title)
			}
			m = send(m, key("esc"))
			if strings.Contains(m.View(), tc.title) {
				t.Errorf("after esc view still shows %q", tc.title)
			}
		})
	}
}

func TestOverlay_SwallowsKeysMeantForTheList(t *testing.T) {
	m := send(newTestModel(), key("b"))
	next, cmd := m.Update(key("q"))
	if cmd != nil {
		t.Error("q inside an overlay returned a command (quit?)")
	}
	if !strings.Contains(next.(Model).View(), "Filter branches") {
		t.Error("q closed the overlay")
	}
}

func TestBranchOverlay_EnterAppliesSelection(t *testing.T) {
	// Nothing is checked on open; j moves to "dev", space checks it → only a1.
	m := send(newTestModel(), key("b"), key("j"), key(" "), key("enter"))
	if got := m.list.CommitCount(); got != 1 {
		t.Errorf("commits shown = %d, want 1", got)
	}
	if !strings.Contains(m.View(), "branch:1/2") {
		t.Error("footer lacks branch:1/2")
	}
}

func TestHighlightOverlay_EnterHighlightsAuthor(t *testing.T) {
	m := send(newTestModel(), key("A"), key("j"), key("enter"))
	if !m.filters.AuthorHighlightActive() {
		t.Fatal("no author highlighted")
	}
	if strings.Contains(m.View(), "Highlight Author") {
		t.Error("overlay still open after enter")
	}
}

// A modal state (overlay, search input, histogram focus) takes user input,
// but app messages must still arrive: a dropped RepoChangedMsg stops the
// watcher for the rest of the session.
func TestModalState_RepoChangeStillReloadsAndRearmsWatcher(t *testing.T) {
	modes := map[string][]tea.Msg{
		"overlay":         {key("b")},
		"search input":    {key("/")},
		"histogram focus": {tea.KeyMsg{Type: tea.KeyTab}},
	}
	for name, enter := range modes {
		t.Run(name, func(t *testing.T) {
			m := send(newTestModel(), enter...)
			if m.overlay == noOverlay && !m.search.IsInputMode() && !m.histogram.IsFocused() {
				t.Fatal("setup did not enter the modal state")
			}
			if _, cmd := m.Update(RepoChangedMsg{}); cmd == nil {
				t.Error("RepoChangedMsg returned no command; watcher is not re-armed")
			}
		})
	}
}

func TestOverlay_ResizeReachesTheModel(t *testing.T) {
	m := send(newTestModel(), key("b"), tea.WindowSizeMsg{Width: 90, Height: 30})
	if m.width != 90 || m.height != 30 {
		t.Errorf("size = %dx%d, want 90x30", m.width, m.height)
	}
}

func TestOverlay_MouseDoesNotScrollTheListBehind(t *testing.T) {
	m := send(newTestModel(), key("b"),
		tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress, Type: tea.MouseWheelDown})
	if c := m.list.SelectedCommit(); c == nil || c.Hash != "b2" {
		t.Errorf("selected commit moved behind the overlay: %v", c)
	}
}
