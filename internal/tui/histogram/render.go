package histogram

import (
	"math"
	"strconv"
	"strings"
	"time"
)

func itoa(n int) string {
	return strconv.Itoa(n)
}

// Braille density characters (5 levels, bottom-up fill)
// Level 0: space (empty)
// Level 1: ⣀ (bottom row)
// Level 2: ⣤ (bottom 2 rows)
// Level 3: ⣶ (bottom 3 rows)
// Level 4: ⣿ (full)
var densityChars = []rune{' ', '⣀', '⣤', '⣶', '⣿'}

// renderHistogram creates the video player timeline view
func renderHistogram(bins []Bin, cursor int, focused bool, width int) string {
	if len(bins) == 0 {
		return ""
	}

	// Find max count for scaling
	maxCount := 0
	for _, b := range bins {
		if b.Count > maxCount {
			maxCount = b.Count
		}
	}
	if maxCount == 0 {
		maxCount = 1
	}

	availableWidth := max(timelineWidth(width), len(bins))

	// Each bin starts at an equal share of the width and fills it.
	binPositions := make([]int, len(bins))
	for i := range bins {
		binPositions[i] = i * availableWidth / len(bins)
	}

	// Find selection range positions
	selStart, selEnd := -1, -1
	for i, bin := range bins {
		if bin.Selected {
			if selStart < 0 {
				selStart = binPositions[i]
			}
			selEnd = binPositions[i]
		}
	}

	// Line 1: Date labels
	dateLabels := renderDateLabels(bins, binPositions, availableWidth)

	// Line 2: Density bars (braille). A bin fills the columns up to the next
	// one, so the bars touch when zoomed in or on a short history.
	var densityLine strings.Builder
	densityLine.WriteString("  ")
	for i, bin := range bins {
		next := availableWidth
		if i+1 < len(bins) {
			next = binPositions[i+1]
		}
		bar := strings.Repeat(string(densityChars[barLevel(bin.Count, maxCount)]), max(next-binPositions[i], 1))
		if bin.Selected {
			bar = SelectedBarStyle.Render(bar)
		} else if bin.Count > 0 {
			bar = BarStyle.Render(bar)
		}
		densityLine.WriteString(bar)
	}

	// Line 3: Track line with selection brackets, * under bars that hold
	// search matches and, when focused, the cursor as ▲ under its bar
	cursorPos := -1
	if focused && cursor >= 0 && cursor < len(bins) {
		cursorPos = binPositions[cursor]
	}
	marked := make(map[int]bool)
	for i, bin := range bins {
		if bin.Matches > 0 {
			marked[binPositions[i]] = true
		}
	}
	var trackLine strings.Builder
	trackLine.WriteString("  ")
	for i := range availableWidth {
		switch {
		case i == cursorPos:
			trackLine.WriteString(SelectedBarStyle.Render("▲"))
		case selStart >= 0 && i == selStart:
			trackLine.WriteString(SelectedBarStyle.Render("["))
		case selEnd >= 0 && i == selEnd:
			trackLine.WriteString(SelectedBarStyle.Render("]"))
		case marked[i]:
			// Search matches, marked like matching rows in the list.
			trackLine.WriteString(MatchStyle.Render("*"))
		case selStart >= 0 && i > selStart && i < selEnd:
			trackLine.WriteString(SelectedBarStyle.Render("━"))
		default:
			trackLine.WriteString(AxisStyle.Render("━"))
		}
	}

	return "  " + AxisStyle.Render(dateLabels) + "\n" + densityLine.String() + "\n" + trackLine.String()
}

// barLevel maps a bin's count to a density level 0-4, linear in the count so
// the bars show how activity rose and fell. Any commit shows as at least
// level 1; the busiest bin is level 4.
func barLevel(count, maxCount int) int {
	if count <= 0 {
		return 0
	}
	level := 1 + int(math.Round(3*float64(count)/float64(max(maxCount, 1))))
	return min(max(level, 1), 4)
}

// timelineWidth is the number of columns the bars use: the width minus a
// two-column margin on each side.
func timelineWidth(width int) int { return width - 4 }

// renderDateLabels creates evenly spaced date labels
func renderDateLabels(bins []Bin, binPositions []int, width int) string {
	if len(bins) == 0 {
		return ""
	}

	// Determine how many labels we can fit
	labelWidth := 8
	maxLabels := min(min(max(width/labelWidth, 2), 5), len(bins))

	// Select which bins to label
	labelIndices := make([]int, maxLabels)
	for i := range maxLabels {
		if maxLabels == 1 {
			labelIndices[i] = 0
		} else {
			labelIndices[i] = (i * (len(bins) - 1)) / (maxLabels - 1)
		}
	}

	// Build label line
	result := make([]byte, width)
	for i := range result {
		result[i] = ' '
	}

	for _, idx := range labelIndices {
		// The label at the right edge names where the timeline ends.
		at := bins[idx].Start
		if idx == len(bins)-1 && idx > 0 {
			at = bins[idx].End.Add(-time.Nanosecond)
		}
		label := at.Format("Jan 02 '06")
		pos := binPositions[idx]

		// Center label on position
		startPos := max(pos-len(label)/2, 0)
		if startPos+len(label) > width {
			startPos = width - len(label)
		}

		// Check for overlap
		canPlace := true
		for j := startPos; j < startPos+len(label) && j < width; j++ {
			if result[j] != ' ' {
				canPlace = false
				break
			}
		}

		if canPlace {
			copy(result[startPos:], label)
		}
	}

	return string(result)
}
