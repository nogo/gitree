package graph

import (
	"math/bits"
	"slices"

	"github.com/nogo/gitree/internal/domain"
)

// CommitNode is the graph layout of one commit row.
type CommitNode struct {
	Lane      int   // assigned column
	MergeFrom []int // lanes merging INTO this commit (for └ rendering)
	ForkTo    []int // lanes forking FROM this commit (for ┐ rendering)
}

// GraphLayout holds the complete graph structure
type GraphLayout struct {
	Nodes       []CommitNode // one per commit, in display order
	MaxLanes    int
	ActiveLanes []LaneSet // lanes with a line through each row (computed during assignLanes)
}

// LaneSet is the set of lanes with a line passing through one row, as a
// bitset: lane n is bit n%64 of word n/64. A map per row cost ~50x more on
// repositories with many parallel branches.
type LaneSet []uint64

// Has reports whether lane is in the set.
func (s LaneSet) Has(lane int) bool {
	w := lane / 64
	return lane >= 0 && w < len(s) && s[w]&(1<<(lane%64)) != 0
}

// Max returns the highest lane in the set, or -1 if it is empty.
func (s LaneSet) Max() int {
	for w, v := range slices.Backward(s) {
		if v != 0 {
			return w*64 + 63 - bits.LeadingZeros64(v)
		}
	}
	return -1
}

func (s *LaneSet) add(lane int) {
	for len(*s) <= lane/64 {
		*s = append(*s, 0)
	}
	(*s)[lane/64] |= 1 << (lane % 64)
}

func (s LaneSet) remove(lane int) {
	if lane/64 < len(s) {
		s[lane/64] &^= 1 << (lane % 64)
	}
}

// with returns a trimmed copy of s plus lane; s is unchanged.
func (s LaneSet) with(lane int) LaneSet {
	n := len(s)
	for n > 0 && s[n-1] == 0 {
		n--
	}
	out := make(LaneSet, max(n, lane/64+1))
	copy(out, s[:n])
	out.add(lane)
	return out
}

// BuildLayout constructs the graph layout from commits
// Commits are expected in display order (newest first)
func BuildLayout(commits []domain.Commit) *GraphLayout {
	layout := &GraphLayout{Nodes: make([]CommitNode, len(commits))}
	layout.assignLanes(commits)
	return layout
}

// assignLanes processes commits top-to-bottom assigning lane positions. A
// lane is active while it waits for a commit further down: the first parent
// of the commit above it.
func (l *GraphLayout) assignLanes(commits []domain.Commit) {
	waiting := make(map[string][]int) // hash → lanes waiting for that commit
	var active LaneSet                // lanes currently waiting
	var freeLanes []int               // released lanes, sorted, reused lowest first

	allocate := func() int {
		if len(freeLanes) > 0 {
			lane := freeLanes[0]
			freeLanes = freeLanes[1:]
			return lane
		}
		l.MaxLanes++
		return l.MaxLanes - 1
	}
	release := func(lane int) {
		active.remove(lane)
		freeLanes = insertSorted(freeLanes, lane)
	}
	waitFor := func(lane int, hash string) {
		active.add(lane)
		waiting[hash] = append(waiting[hash], lane)
	}

	l.ActiveLanes = make([]LaneSet, len(commits))
	for i := range commits {
		c, node := &commits[i], &l.Nodes[i]

		targeting := waiting[c.Hash]
		delete(waiting, c.Hash)
		slices.Sort(targeting)

		if len(targeting) > 0 {
			// Leftmost waiting lane continues; the others merge here.
			node.Lane = targeting[0]
			for _, lane := range targeting[1:] {
				node.MergeFrom = append(node.MergeFrom, lane)
				release(lane)
			}
		} else {
			node.Lane = allocate()
		}

		if len(c.Parents) == 0 {
			release(node.Lane) // root commit
		} else {
			waitFor(node.Lane, c.Parents[0])
			for _, parent := range c.Parents[1:] {
				lane := allocate()
				waitFor(lane, parent)
				node.ForkTo = append(node.ForkTo, lane)
			}
		}

		l.ActiveLanes[i] = active.with(node.Lane)
	}

	l.MaxLanes = max(l.MaxLanes, 1)
}

// ActiveLanesAt returns which lanes are active at a given row
// Uses pre-computed values from assignLanes
func (l *GraphLayout) ActiveLanesAt(row int) LaneSet {
	if row < 0 || row >= len(l.ActiveLanes) {
		return nil
	}
	return l.ActiveLanes[row]
}

// MaxLaneAt returns the highest lane number used at a given row
func (l *GraphLayout) MaxLaneAt(row int) int {
	if row < 0 || row >= len(l.Nodes) {
		return 0
	}

	node := &l.Nodes[row]
	maxLane := max(node.Lane, l.ActiveLanes[row].Max())
	for _, lane := range node.MergeFrom {
		maxLane = max(maxLane, lane)
	}
	for _, lane := range node.ForkTo {
		maxLane = max(maxLane, lane)
	}
	return maxLane
}

// insertSorted inserts v into sorted slice s maintaining order
func insertSorted(s []int, v int) []int {
	i, _ := slices.BinarySearch(s, v)
	return slices.Insert(s, i, v)
}
