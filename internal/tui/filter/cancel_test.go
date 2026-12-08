package filter

import (
	"reflect"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nogo/gitree/internal/domain"
)

var (
	keySpace = tea.KeyMsg{Type: tea.KeySpace}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
)

var testCommits = []domain.Commit{
	{Hash: "a", Author: "Alice", Email: "alice@example.com", Tags: []string{"v1"}},
	{Hash: "b", Author: "Bob", Email: "bob@example.com", Tags: []string{"v2"}},
}

// overlaySession opens a multi-select overlay, toggles the item under the
// cursor, then leaves with leave. It returns the selection before opening and
// after leaving, both sorted.
type overlaySession func(leave tea.KeyMsg) (before, after []string)

func sorted(s []string) []string {
	out := append([]string{}, s...)
	slices.Sort(out)
	return out
}

var overlays = map[string]overlaySession{
	"branch": func(leave tea.KeyMsg) ([]string, []string) {
		f := NewBranchFilter([]domain.Branch{{Name: "main"}, {Name: "dev"}})
		before := sorted(f.SelectedBranches())
		f.Open(80, 40)
		f, _, _, _ = f.Update(keySpace)
		f, _, _, _ = f.Update(leave)
		return before, sorted(f.SelectedBranches())
	},
	"author": func(leave tea.KeyMsg) ([]string, []string) {
		f := NewAuthorFilter(testCommits)
		before := sorted(f.SelectedEmails())
		f.Open(80, 40)
		f, _, _, _ = f.Update(keySpace)
		f, _, _, _ = f.Update(leave)
		return before, sorted(f.SelectedEmails())
	},
	"tag": func(leave tea.KeyMsg) ([]string, []string) {
		f := NewTagFilter(testCommits)
		before := sorted(f.SelectedTags())
		f.Open(80, 40)
		f, _, _, _ = f.Update(keySpace)
		f, _, _, _ = f.Update(leave)
		return before, sorted(f.SelectedTags())
	},
}

func TestOverlay_EscRestoresSelectionFromOpen(t *testing.T) {
	for name, session := range overlays {
		t.Run(name, func(t *testing.T) {
			before, after := session(keyEsc)
			if !reflect.DeepEqual(before, after) {
				t.Errorf("after Esc selection = %v, want %v as on open", after, before)
			}
		})
	}
}

func TestOverlay_EnterKeepsToggle(t *testing.T) {
	for name, session := range overlays {
		t.Run(name, func(t *testing.T) {
			before, after := session(keyEnter)
			if reflect.DeepEqual(before, after) {
				t.Errorf("after Enter selection = %v, toggle lost", after)
			}
		})
	}
}

func TestBranchOverlay_EscAfterReloadDoesNotRestoreDeletedBranch(t *testing.T) {
	f := NewBranchFilter([]domain.Branch{{Name: "main"}, {Name: "gone"}})
	f.SetSelected("main", true)
	f.SetSelected("gone", true)
	f.Open(80, 40)
	f.UpdateBranches([]domain.Branch{{Name: "main"}, {Name: "new"}})
	f, _, _, _ = f.Update(keyEsc)
	if got, want := sorted(f.SelectedBranches()), []string{"main"}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection after Esc = %v, want %v", got, want)
	}
}
