package histogram

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

func TestBarLevel(t *testing.T) {
	tests := []struct {
		count, max, want int
	}{
		{0, 50, 0},
		{1, 1, 4},
		{1, 50, 1},
		{50, 50, 4},
		// linear: a quiet bin stays visible at level 1, half the busiest is 3
		{5, 50, 1},
		{25, 50, 3},
		{40, 50, 3},
		{45, 50, 4},
	}
	for _, tc := range tests {
		if got := barLevel(tc.count, tc.max); got != tc.want {
			t.Errorf("barLevel(%d, %d) = %d, want %d", tc.count, tc.max, got, tc.want)
		}
	}
}

func TestSelectTime(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	bins := make([]Bin, 5) // one per day, Jan 1 to Jan 6
	for i := range bins {
		bins[i] = Bin{Start: day(i + 1), End: day(i + 2)}
	}
	tests := []struct {
		name               string
		start, end         time.Time
		wantStart, wantEnd int
	}{
		{"inside one bin", day(2).Add(time.Hour), day(2).Add(2 * time.Hour), 1, 1},
		{"bins that overlap the range", day(2).Add(time.Hour), day(4).Add(time.Hour), 1, 3},
		{"end is exclusive", day(2), day(4), 1, 2},
		{"open start", time.Time{}, day(3), 0, 1},
		{"open end", day(4), time.Time{}, 3, 4},
		{"no overlap clears", day(9), day(10), -1, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := Histogram{bins: slices.Clone(bins), selectionStart: -1, selectionEnd: -1}
			h.SelectTime(tc.start, tc.end)
			if h.selectionStart != tc.wantStart || h.selectionEnd != tc.wantEnd {
				t.Errorf("selection = [%d,%d], want [%d,%d]", h.selectionStart, h.selectionEnd, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

func TestSetMatches_CountsIntoBins(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 12, 0, 0, 0, time.UTC) }
	h := Histogram{bins: []Bin{
		{Start: day(1), End: day(2)},
		{Start: day(2), End: day(3)},
	}}
	h.SetMatches([]time.Time{day(1), day(2), day(2).Add(time.Hour), day(9)})
	if h.bins[0].Matches != 1 || h.bins[1].Matches != 2 {
		t.Errorf("matches = %d, %d, want 1, 2", h.bins[0].Matches, h.bins[1].Matches)
	}
	h.SetMatches(nil)
	if h.bins[0].Matches != 0 || h.bins[1].Matches != 0 {
		t.Error("SetMatches(nil) kept marks")
	}
}

func TestSpace_SetsOneEndThenTheOther(t *testing.T) {
	// Each step moves the cursor to bin, then presses Space ("x" clears).
	type step struct {
		bin int
		key string
	}
	tests := []struct {
		name               string
		steps              []step
		wantStart, wantEnd int
		wantMarking        bool
	}{
		{"first press selects one bin and waits", []step{{2, "space"}}, 2, 2, true},
		{"second press forward", []step{{1, "space"}, {3, "space"}}, 1, 3, false},
		{"second press backward", []step{{3, "space"}, {1, "space"}}, 1, 3, false},
		{"same bin twice", []step{{2, "space"}, {2, "space"}}, 2, 2, false},
		{"third press starts a new range", []step{{1, "space"}, {3, "space"}, {4, "space"}}, 4, 4, true},
		{"x clears and forgets the first end", []step{{1, "space"}, {1, "x"}, {3, "space"}}, 3, 3, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := Histogram{bins: make([]Bin, 5), selectionStart: -1, selectionEnd: -1, anchor: -1, focused: true, visible: true, viewEnd: 5}
			for _, s := range tc.steps {
				h.cursor = s.bin
				code := ' '
				if s.key == "x" {
					code = 'x'
				}
				h, _, _ = h.Update(tea.KeyPressMsg{Code: code, Text: string(code)})
			}
			if h.selectionStart != tc.wantStart || h.selectionEnd != tc.wantEnd {
				t.Errorf("range = %d..%d, want %d..%d", h.selectionStart, h.selectionEnd, tc.wantStart, tc.wantEnd)
			}
			if h.IsMarking() != tc.wantMarking {
				t.Errorf("IsMarking = %v, want %v", h.IsMarking(), tc.wantMarking)
			}
		})
	}
}

func TestTimeline_OneBinPerColumnAndBarsTouch(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, d) }
	commitsOver := func(days int) []domain.Commit {
		var cs []domain.Commit
		for d := days; d >= 0; d-- { // newest first, one commit a day
			cs = append(cs, domain.Commit{Date: day(d)})
		}
		return cs
	}
	const width = 44 // 40 columns of bars
	tests := []struct {
		name     string
		days     int
		wantBins int
	}{
		{"a long history gets one bin per column", 400, 40},
		{"a short history gets one bin per day", 9, 10},
		{"one day is one bin", 0, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(commitsOver(tc.days), width)
			if len(h.bins) != tc.wantBins {
				t.Errorf("bins = %d, want %d", len(h.bins), tc.wantBins)
			}
			bars := strings.Split(text.Strip(h.View()), "\n")[1]
			if got := strings.TrimSpace(bars); utf8.RuneCountInString(got) != 40 || strings.Contains(got, " ") {
				t.Errorf("bars don't fill the 40 columns: %q", bars)
			}
		})
	}
}

func TestRecalculate_DatesOutOfGraphOrder(t *testing.T) {
	day := func(y int) time.Time { return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name    string
		commits []domain.Commit // graph order: children first
	}{
		{"child dated before its parent", []domain.Commit{{Date: day(1970)}, {Date: day(2026)}}},
		{"newest in the middle", []domain.Commit{{Date: day(2020)}, {Date: day(2026)}, {Date: day(2010)}}},
		{"all on one instant", []domain.Commit{{Date: day(2026)}, {Date: day(2026)}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(tc.commits, 44) // panicked on a negative bin count
			total := 0
			for _, b := range h.bins {
				total += b.Count
			}
			if len(h.bins) == 0 || total != len(tc.commits) {
				t.Errorf("bins = %d, commits counted = %d, want all %d", len(h.bins), total, len(tc.commits))
			}
		})
	}
}
