package histogram

import "testing"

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

func TestZoomToSelection(t *testing.T) {
	tests := []struct {
		name             string
		bins, start, end int
		wantStart        int
		wantEnd          int
	}{
		{"fits selection with a margin", 60, 10, 15, 9, 17},
		{"at least 5 bins", 60, 30, 30, 28, 33},
		{"clamped at the left edge", 60, 0, 2, 0, 5},
		{"clamped at the right edge", 60, 58, 59, 55, 60},
		{"no zoom when the selection spans everything", 6, 0, 5, 0, 6},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := Histogram{bins: make([]Bin, tc.bins), viewEnd: tc.bins, selectionStart: tc.start, selectionEnd: tc.end, visible: true}
			h.zoomToSelection()
			if h.viewStart != tc.wantStart || h.viewEnd != tc.wantEnd {
				t.Errorf("view = [%d,%d), want [%d,%d)", h.viewStart, h.viewEnd, tc.wantStart, tc.wantEnd)
			}
			if h.cursor < h.viewStart || h.cursor >= h.viewEnd {
				t.Errorf("cursor %d outside view", h.cursor)
			}
		})
	}
}
