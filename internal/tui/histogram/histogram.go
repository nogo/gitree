package histogram

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/nogo/gitree/internal/domain"
)

// Bin represents a time bucket with commit count
type Bin struct {
	Start    time.Time
	End      time.Time
	Count    int
	Matches  int // search matches in this bin, shown as marks
	Selected bool
}

// Histogram displays commit density over time
type Histogram struct {
	bins           []Bin
	cursor         int // current bin position when focused
	selectionStart int // -1 if no selection
	selectionEnd   int // -1 if no selection
	// anchor is the bin the first Space marked, waiting for the second to
	// close the range; -1 when no range is being set.
	anchor  int
	focused bool
	visible bool
	width   int
	height  int // bar height (not including axis)
	// Viewport for zoom
	viewStart int // first visible bin index
	viewEnd   int // last visible bin index (exclusive)
	zoomLevel int // 0=full, 1=50%, 2=25%, 3=12.5%
	// matchDates are the dates of the current search matches; Recalculate
	// counts them into the new bins.
	matchDates []time.Time
}

// New creates a histogram from commits
func New(commits []domain.Commit, width int) Histogram {
	h := Histogram{
		selectionStart: -1,
		selectionEnd:   -1,
		anchor:         -1,
		visible:        true,
		width:          width,
		height:         5,
		zoomLevel:      0,
	}
	h.Recalculate(commits, width)
	return h
}

// Recalculate rebuilds bins from commits
func (h *Histogram) Recalculate(commits []domain.Commit, width int) {
	h.width = width
	h.anchor = -1 // bins change, so a marked bin means something else
	if len(commits) == 0 {
		h.bins = nil
		return
	}

	// Find date range
	oldest := commits[len(commits)-1].Date
	newest := commits[0].Date

	// Determine bin granularity based on date range
	duration := newest.Sub(oldest)
	var binDuration time.Duration
	var binCount int

	// Available width for bars (minus margins)
	maxBins := min(max((width-10)/2, 5), 60) // each bar is ~2 chars wide

	switch {
	case duration < 30*24*time.Hour: // < 30 days: daily
		binDuration = 24 * time.Hour
		binCount = int(duration/(24*time.Hour)) + 1
	case duration < 180*24*time.Hour: // < 6 months: weekly
		binDuration = 7 * 24 * time.Hour
		binCount = int(duration/(7*24*time.Hour)) + 1
	default: // >= 6 months: monthly (approx 30 days)
		binDuration = 30 * 24 * time.Hour
		binCount = int(duration/(30*24*time.Hour)) + 1
	}

	// Clamp bin count to available width
	if binCount > maxBins {
		binCount = maxBins
		binDuration = duration / time.Duration(binCount-1)
	}
	if binCount < 1 {
		binCount = 1
	}

	// Create bins
	h.bins = make([]Bin, binCount)
	for i := range h.bins {
		h.bins[i].Start = oldest.Add(time.Duration(i) * binDuration)
		h.bins[i].End = oldest.Add(time.Duration(i+1) * binDuration)
	}
	// Ensure last bin captures newest commit
	if len(h.bins) > 0 {
		h.bins[len(h.bins)-1].End = newest.Add(time.Hour)
	}

	// Count commits per bin
	for _, c := range commits {
		if i := h.binOf(c.Date); i >= 0 {
			h.bins[i].Count++
		}
	}
	h.countMatches()

	// Reset cursor if out of bounds
	if h.cursor >= len(h.bins) {
		h.cursor = len(h.bins) - 1
	}
	if h.cursor < 0 {
		h.cursor = 0
	}

	// Initialize viewport to show all bins
	h.viewStart = 0
	h.viewEnd = len(h.bins)
	h.zoomLevel = 0

	// Reapply selection state to bins
	h.updateSelectionState()
}

// Update handles keyboard input, returns (updated, cmd, selectionChanged)
func (h Histogram) Update(msg tea.Msg) (Histogram, tea.Cmd, bool) {
	if !h.focused || !h.visible {
		return h, nil, false
	}

	selectionChanged := false

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "h", "left":
			if h.cursor > 0 {
				h.cursor--
				h.ensureCursorVisible()
			}
		case "l", "right":
			if h.cursor < len(h.bins)-1 {
				h.cursor++
				h.ensureCursorVisible()
			}
		case "x":
			h.anchor = -1
			if h.selectionStart >= 0 {
				h.clearSelection()
				selectionChanged = true
			}
		case "space":
			h.mark()
			selectionChanged = true
		case "+", "=":
			// Zoom in (center on cursor)
			h.zoomIn()
		case "-", "_":
			// Zoom out
			h.zoomOut()
		case "H":
			// Pan left (jump)
			h.panLeft()
		case "L":
			// Pan right (jump)
			h.panRight()
		}
	}

	return h, nil, selectionChanged
}

// mark handles Space: the first press selects the bin under the cursor and
// remembers it, the second selects everything between it and the cursor,
// in either direction. The range filters after each press.
func (h *Histogram) mark() {
	if h.anchor < 0 {
		h.anchor = h.cursor
		h.selectionStart, h.selectionEnd = h.cursor, h.cursor
	} else {
		h.selectionStart, h.selectionEnd = min(h.anchor, h.cursor), max(h.anchor, h.cursor)
		h.anchor = -1
	}
	h.updateSelectionState()
}

// IsMarking reports whether one end of a range is set and Space sets the other.
func (h Histogram) IsMarking() bool { return h.anchor >= 0 }

// zoomIn halves the visible range, centered on cursor
func (h *Histogram) zoomIn() {
	if len(h.bins) == 0 {
		return
	}
	// Max zoom: show at least 5 bins
	viewSize := h.viewEnd - h.viewStart
	if viewSize <= 5 {
		return
	}

	h.zoomLevel++
	newSize := max(viewSize/2, 5)

	// Center on cursor
	center := h.cursor
	h.viewStart = center - newSize/2
	h.viewEnd = h.viewStart + newSize

	// Clamp to bounds
	if h.viewStart < 0 {
		h.viewStart = 0
		h.viewEnd = newSize
	}
	if h.viewEnd > len(h.bins) {
		h.viewEnd = len(h.bins)
		h.viewStart = max(h.viewEnd-newSize, 0)
	}
}

// zoomOut doubles the visible range
func (h *Histogram) zoomOut() {
	if len(h.bins) == 0 {
		return
	}
	if h.zoomLevel == 0 {
		return // Already at full view
	}

	h.zoomLevel--
	viewSize := h.viewEnd - h.viewStart
	newSize := min(viewSize*2, len(h.bins))

	// Center on current view
	center := (h.viewStart + h.viewEnd) / 2
	h.viewStart = center - newSize/2
	h.viewEnd = h.viewStart + newSize

	// Clamp to bounds
	if h.viewStart < 0 {
		h.viewStart = 0
		h.viewEnd = newSize
	}
	if h.viewEnd > len(h.bins) {
		h.viewEnd = len(h.bins)
		h.viewStart = max(h.viewEnd-newSize, 0)
	}

	// Full zoom out
	if h.zoomLevel == 0 {
		h.viewStart = 0
		h.viewEnd = len(h.bins)
	}
}

// panLeft moves viewport left
func (h *Histogram) panLeft() {
	if h.viewStart <= 0 {
		return
	}
	viewSize := h.viewEnd - h.viewStart
	shift := max(viewSize/4, 1)
	h.viewStart -= shift
	h.viewEnd -= shift
	if h.viewStart < 0 {
		h.viewStart = 0
		h.viewEnd = viewSize
	}
}

// panRight moves viewport right
func (h *Histogram) panRight() {
	if h.viewEnd >= len(h.bins) {
		return
	}
	viewSize := h.viewEnd - h.viewStart
	shift := max(viewSize/4, 1)
	h.viewStart += shift
	h.viewEnd += shift
	if h.viewEnd > len(h.bins) {
		h.viewEnd = len(h.bins)
		h.viewStart = h.viewEnd - viewSize
	}
}

// ensureCursorVisible scrolls viewport if cursor is outside
func (h *Histogram) ensureCursorVisible() {
	if h.cursor < h.viewStart {
		shift := h.viewStart - h.cursor
		h.viewStart -= shift
		h.viewEnd -= shift
	} else if h.cursor >= h.viewEnd {
		shift := h.cursor - h.viewEnd + 1
		h.viewStart += shift
		h.viewEnd += shift
	}
}

func (h *Histogram) clearSelection() {
	h.selectionStart = -1
	h.selectionEnd = -1
	h.updateSelectionState()
}

func (h *Histogram) updateSelectionState() {
	for i := range h.bins {
		h.bins[i].Selected = h.selectionStart >= 0 &&
			i >= h.selectionStart && i <= h.selectionEnd
	}
}

// View renders the histogram
func (h Histogram) View() string {
	if !h.visible || len(h.bins) == 0 {
		return ""
	}
	// Get visible bins
	visibleBins := h.bins[h.viewStart:h.viewEnd]
	// Adjust cursor relative to viewport
	relativeCursor := h.cursor - h.viewStart
	return renderHistogram(visibleBins, relativeCursor, h.focused, h.width)
}

// Status describes the bin under the cursor and the zoom level, for the
// footer: "cursor Oct 12 '20 · 3 commits · 1 match · zoom 25%". Empty when
// unfocused and fully zoomed out. The range comes from the query, not from
// here: bins are coarser than the dates it holds.
func (h Histogram) Status() string {
	if !h.visible || len(h.bins) == 0 {
		return ""
	}
	var parts []string
	if h.focused {
		bin := h.bins[h.cursor]
		parts = append(parts, "cursor "+bin.Start.Format("Jan 02 '06"), plural(bin.Count, "commit"))
		if len(h.matchDates) > 0 {
			parts = append(parts, plural(bin.Matches, "match"))
		}
	}
	if size := h.viewEnd - h.viewStart; size < len(h.bins) {
		parts = append(parts, "zoom "+itoa(size*100/len(h.bins))+"%")
	}
	return strings.Join(parts, " · ")
}

// SelectedRange returns the time range of selected bins
func (h Histogram) SelectedRange() (start, end time.Time, hasSelection bool) {
	if h.selectionStart < 0 || len(h.bins) == 0 {
		return time.Time{}, time.Time{}, false
	}
	return h.bins[h.selectionStart].Start, h.bins[h.selectionEnd].End, true
}

// SelectTime highlights the bins that overlap [start, end); a zero bound is
// open. No overlap clears the selection. It is how a typed date shows up in
// the histogram.
func (h *Histogram) SelectTime(start, end time.Time) {
	h.clearSelection()
	for i, b := range h.bins {
		if (!end.IsZero() && !b.Start.Before(end)) || (!start.IsZero() && !b.End.After(start)) {
			continue
		}
		if h.selectionStart < 0 {
			h.selectionStart = i
		}
		h.selectionEnd = i
	}
	h.updateSelectionState()
}

// SetMatches marks the bins that hold search matches. nil clears the marks.
func (h *Histogram) SetMatches(dates []time.Time) {
	h.matchDates = dates
	h.countMatches()
}

func (h *Histogram) countMatches() {
	for i := range h.bins {
		h.bins[i].Matches = 0
	}
	for _, d := range h.matchDates {
		if i := h.binOf(d); i >= 0 {
			h.bins[i].Matches++
		}
	}
}

// binOf returns the bin that holds t, or -1. Bins are sorted and adjacent,
// so a binary search keeps a full recount at O(commits log bins).
func (h *Histogram) binOf(t time.Time) int {
	i, found := slices.BinarySearchFunc(h.bins, t, func(b Bin, t time.Time) int {
		switch {
		case t.Before(b.Start):
			return 1
		case !t.Before(b.End):
			return -1
		}
		return 0
	})
	if !found {
		return -1
	}
	return i
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	if word == "match" {
		return itoa(n) + " matches"
	}
	return itoa(n) + " " + word + "s"
}

// SetFocused sets focus state
func (h *Histogram) SetFocused(focused bool) {
	h.focused = focused
	h.anchor = -1 // a half-set range doesn't outlive the visit
}

// IsFocused returns focus state
func (h Histogram) IsFocused() bool {
	return h.focused
}

// SetVisible sets visibility
func (h *Histogram) SetVisible(visible bool) {
	h.visible = visible
}

// IsVisible returns visibility
func (h Histogram) IsVisible() bool {
	return h.visible
}

// Toggle toggles visibility
func (h *Histogram) Toggle() {
	h.visible = !h.visible
}

// HasSelection returns whether a time range is selected
func (h Histogram) HasSelection() bool {
	return h.selectionStart >= 0
}

// Reset clears selection
func (h *Histogram) Reset() {
	h.anchor = -1
	h.clearSelection()
}

// Height returns total rendered height: date labels, density bars and the
// track line. Cursor details go to the footer (see Status), so focusing the
// histogram doesn't cost rows.
func (h Histogram) Height() int {
	if !h.visible || len(h.bins) == 0 {
		return 0
	}
	return 3
}
