package query

import (
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nogo/gitree/internal/domain"
)

func newTestBar() Bar {
	b := NewBar()
	b.now = func() time.Time { return now }
	b.SetSource(NewSource(&domain.Repository{Commits: []domain.Commit{
		{Author: "Alice"}, {Author: "Alice"}, {Author: "Alina"},
	}}))
	return b
}

// press sends keys to the bar; a string is typed as runes.
func press(b Bar, keys ...any) (Bar, *Query) {
	var applied *Query
	for _, k := range keys {
		var msgs []tea.KeyPressMsg
		if code, ok := k.(rune); ok {
			msgs = append(msgs, tea.KeyPressMsg{Code: code})
		} else {
			for _, r := range k.(string) {
				msgs = append(msgs, tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
		for _, km := range msgs {
			var ev Event
			b, ev, _ = b.Update(km)
			applied = ev.Applied
		}
	}
	return b, applied
}

func TestBar_Enter(t *testing.T) {
	tests := []struct {
		name string
		keys []any
		want string // applied query; "" = line still open
	}{
		{"without a pick applies the line as typed", []any{"@ali", tea.KeyEnter}, "author:ali"},
		{"after Down takes the picked suggestion", []any{"@ali", tea.KeyDown, tea.KeyDown, tea.KeyEnter}, "author:Alina"},
		{"Up back past the first unpicks", []any{"@ali", tea.KeyDown, tea.KeyUp, tea.KeyEnter}, "author:ali"},
		{"a picked qualifier alone keeps the line open", []any{"au", tea.KeyDown, tea.KeyEnter}, ""},
		{"Tab without a pick takes the first", []any{"@ali", tea.KeyTab, tea.KeyEnter}, "author:Alice"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newTestBar()
			b.Open("", "")
			b, applied := press(b, tc.keys...)
			switch {
			case tc.want == "" && applied != nil:
				t.Errorf("applied %q, want the line open", applied.String())
			case tc.want == "" && b.Value() != "author:":
				t.Errorf("line = %q, want author:", b.Value())
			case tc.want != "" && applied == nil:
				t.Fatalf("not applied, line %q", b.Value())
			case tc.want != "" && applied.String() != tc.want:
				t.Errorf("applied %q, want %q", applied.String(), tc.want)
			}
		})
	}
}

func TestBar_ScrollsThroughEverySuggestion(t *testing.T) {
	var commits []domain.Commit
	for i := range 20 {
		commits = append(commits, domain.Commit{Author: fmt.Sprintf("dev%02d", i)})
	}
	b := NewBar()
	b.SetSource(NewSource(&domain.Repository{Commits: commits}))
	b.Open("", "")
	b, _ = press(b, "@dev")
	if _, _, _, total := b.Suggestions(); total != 20 {
		t.Fatalf("total = %d, want all 20", total)
	}
	for range 10 {
		b, _ = press(b, tea.KeyDown)
	}
	window, picked, first, _ := b.Suggestions()
	if len(window) != VisibleSuggestions || window[picked].Token != "author:dev09" {
		t.Errorf("picked %q in a window of %d, want author:dev09 in %d", window[picked].Token, len(window), VisibleSuggestions)
	}
	if first != 10-VisibleSuggestions {
		t.Errorf("window starts at %d, want %d", first, 10-VisibleSuggestions)
	}
	b, _ = press(b, tea.KeyPgDown, tea.KeyPgDown)
	if window, picked, _, _ := b.Suggestions(); window[picked].Token != "author:dev19" {
		t.Errorf("PgDn stopped at %q, want the last", window[picked].Token)
	}
	b, _ = press(b, tea.KeyPgUp, tea.KeyPgUp, tea.KeyPgUp, tea.KeyPgUp)
	if window, picked, first, _ := b.Suggestions(); first != 0 || window[picked].Token != "author:dev00" {
		t.Errorf("PgUp stopped at %q, window %d, want the first", window[picked].Token, first)
	}
}
