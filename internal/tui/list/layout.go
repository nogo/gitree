package list

// RowLayout defines fixed column widths for consistent rendering.
// Calculated once per render pass, reused for all rows.
//
// Layout: | Cursor | Graph | Message (with badges) | Author | Date | Hash |
type RowLayout struct {
	Cursor  int // cursor indicator width (2: "> " or "  ")
	Graph   int // graph column width (capped)
	Message int // commit message width (includes badges, flexible)
	Author  int // author name width (fixed)
	Date    int // relative date width (fixed)
	Hash    int // short hash width (fixed)
}

// Layout constants - single source of truth
const (
	ColCursor     = 2
	ColAuthor     = 12
	ColDate       = 10
	ColHash       = 7
	MaxGraphWidth = 40 // cap graph to prevent overflow with many branches

	// Below NarrowWidth the hash column is hidden (the expanded commit shows
	// it) and the author column shrinks, so the message keeps room to read.
	NarrowWidth     = 90
	ColAuthorNarrow = 8

	// Minimum message width
	minMessageWidth = 20

	// Badges may always take this many cells, even in a narrow message column
	minBadgeWidth = 16
)

// NewRowLayout calculates column widths based on terminal width and graph lanes.
// This should be called once per render pass, not per row.
func NewRowLayout(termWidth, graphLanes int) RowLayout {
	return NewRowLayoutWithGraph(termWidth, graphLanes*2)
}

// NewRowLayoutWithGraph creates a layout with a specific graph width.
// Used for dynamic viewport-based graph sizing.
func NewRowLayoutWithGraph(termWidth, graphWidth int) RowLayout {
	l := RowLayout{
		Cursor: ColCursor,
		Graph:  min(max(graphWidth, 2), MaxGraphWidth),
		Author: ColAuthor,
		Date:   ColDate,
		Hash:   ColHash,
	}
	if termWidth < NarrowWidth {
		l.Author = ColAuthorNarrow
		l.Hash = 0
	}
	l.Message = max(termWidth-l.fixedWidth(), minMessageWidth)
	return l
}

// fixedWidth is the width of every column but the message, with separators:
// one space after the graph, two before author, date and (if shown) hash.
func (l RowLayout) fixedWidth() int {
	w := l.Cursor + l.Graph + 1 + 2 + l.Author + 2 + l.Date
	if l.Hash > 0 {
		w += 2 + l.Hash
	}
	return w
}

// TotalWidth returns the total row width
func (l RowLayout) TotalWidth() int {
	return l.fixedWidth() + l.Message
}

// GraphMaxLanes returns the max lanes that fit in the graph column
func (l RowLayout) GraphMaxLanes() int {
	return l.Graph / 2
}
