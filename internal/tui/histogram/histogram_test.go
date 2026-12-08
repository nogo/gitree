package histogram

import (
	"slices"
	"testing"
	"time"
)

func TestBarLevel(t *testing.T) {
	tests := []struct {
		count, max, want int
	}{
		{0, 50, 0},
		{1, 1, 4},
		{1, 50, 1},
		{50, 50, 4},
		// linear scaling gave 5*4/50 = 0 -> 1; log keeps mid-sized bins visible
		{5, 50, 2},
		{20, 50, 3},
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
