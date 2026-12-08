package insights

import (
	"testing"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

func TestArea(t *testing.T) {
	tests := []struct {
		subject string
		want    string
		ok      bool
	}{
		{"tui: replace overlays", "tui", true},
		{"fix(api): retry", "api", true},
		{"feat(API)!: drop v1", "api", true},
		{"fix: typo", "fix", true},
		{"Merge branch 'x': y", "", false},
		{"no prefix here", "", false},
		{"a-very-long-prefix-that-is-not-an-area: x", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.subject, func(t *testing.T) {
			got, ok := area(tt.subject)
			if got != tt.want || ok != tt.ok {
				t.Errorf("area(%q) = %q, %v; want %q, %v", tt.subject, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestComputeAreas(t *testing.T) {
	d := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	commits := []domain.Commit{
		{Message: "tui: a", Date: d},
		{Message: "git: b", Date: d.AddDate(0, 0, 2)},
		{Message: "tui: c", Date: d.AddDate(0, 0, 1)},
		{Message: "unprefixed"},
	}
	r := ComputeAreas(commits)
	if r.Total != 4 || r.Prefixed != 3 || len(r.Rows) != 2 {
		t.Fatalf("report: %+v", r)
	}
	if got := r.Rows[0]; got.Name != "tui" || got.Commits != 2 || !got.Last.Equal(d.AddDate(0, 0, 1)) {
		t.Errorf("top area = %+v", got)
	}
}

func TestComputeQuarters(t *testing.T) {
	at := func(y int, m time.Month) time.Time { return time.Date(y, m, 10, 0, 0, 0, 0, time.UTC) }
	commits := []domain.Commit{
		{Email: "a", Date: at(2026, 5)}, // 2026 Q2
		{Email: "c", Date: at(2026, 4)}, // 2026 Q2, first and last
		{Email: "a", Date: at(2026, 1)}, // 2026 Q1
		{Email: "b", Date: at(2026, 2)}, // 2026 Q1, b's only commit: new and gone
		{Email: "a", Date: at(2025, 11)},
	}
	got := ComputeQuarters(commits)
	want := []Quarter{
		{Year: 2026, Q: 2, Active: 2, New: 1, Gone: 0}, // the newest quarter never counts gone
		{Year: 2026, Q: 1, Active: 2, New: 1, Gone: 1},
		{Year: 2025, Q: 4, Active: 1, New: 1, Gone: 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("quarter %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if ComputeQuarters(nil) != nil {
		t.Error("no commits should give no quarters")
	}
}

func TestComputeRhythmUsesCommitterZone(t *testing.T) {
	berlin := time.FixedZone("CET", 3600)
	// Monday 2026-01-05 09:30 in Berlin is 08:30 UTC; the habit is 9 o'clock.
	r := ComputeRhythm([]domain.Commit{{Date: time.Date(2026, 1, 5, 9, 30, 0, 0, berlin)}})
	if r[0][9] != 1 {
		t.Errorf("Monday 9:00 = %d, want 1", r[0][9])
	}
}
