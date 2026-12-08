package histogram

import (
	"math"
	"strconv"
	"strings"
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

	// Available width for the timeline (minus margins)
	availableWidth := max(width-4, len(bins))

	// Calculate position for each bin (evenly distributed)
	binPositions := make([]int, len(bins))
	for i := range bins {
		if len(bins) == 1 {
			binPositions[i] = availableWidth / 2
		} else {
			binPositions[i] = (i * (availableWidth - 1)) / (len(bins) - 1)
		}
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

	// Line 2: Density bars (braille)
	var densityLine strings.Builder
	densityLine.WriteString("  ")
	pos := 0
	for i, bin := range bins {
		// Fill spaces to reach bin position
		for pos < binPositions[i] {
			densityLine.WriteString(" ")
			pos++
		}
		char := string(densityChars[barLevel(bin.Count, maxCount)])
		if bin.Selected {
			char = SelectedBarStyle.Render(char)
		} else if bin.Count > 0 {
			char = BarStyle.Render(char)
		}
		densityLine.WriteString(char)
		pos++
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

// barLevel maps a bin's count to a density level 0-4 on a log scale, so one
// busy month doesn't flatten every other bin to the minimum. Any commit
// shows as at least level 1; the busiest bin is level 4.
func barLevel(count, maxCount int) int {
	if count <= 0 {
		return 0
	}
	if maxCount <= 1 {
		return 4
	}
	level := 1 + int(math.Round(3*math.Log(float64(count))/math.Log(float64(maxCount))))
	return min(max(level, 1), 4)
}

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
		label := bins[idx].Start.Format("Jan 02 '06")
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
