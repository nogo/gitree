package graph

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

// Renderer handles graph visualization for commit lists
type Renderer struct {
	commits    []domain.Commit
	branches   []domain.Branch
	head       string
	colors     *ColorPalette
	branchTips map[string]bool
	remoteRefs map[string]bool // short names of remote-tracking refs, e.g. "origin/feature/x"
	layout     *GraphLayout
	rowRender  *RowRenderer
}

// NewRenderer creates a graph renderer for the given commits
func NewRenderer(commits []domain.Commit, branches []domain.Branch, head string) *Renderer {
	// Build branch tips lookup
	tips := make(map[string]bool)
	remotes := make(map[string]bool)
	for _, b := range branches {
		tips[b.HeadHash] = true
		if b.IsRemote {
			remotes[b.Name] = true
		}
	}

	// Build the DAG layout
	layout := BuildLayout(commits)
	colors := NewColorPalette()

	return &Renderer{
		commits:    commits,
		branches:   branches,
		head:       head,
		colors:     colors,
		branchTips: tips,
		remoteRefs: remotes,
		layout:     layout,
		rowRender:  NewRowRenderer(layout, colors),
	}
}

// Width returns the display width of the graph column
func (r *Renderer) Width() int {
	// Each lane takes 2 chars (symbol + connector/space)
	return r.layout.MaxLanes * 2
}

// SetDisplayWidth sets the maximum display width for the graph.
// This prevents drawing connections to lanes that would be truncated.
func (r *Renderer) SetDisplayWidth(width int) {
	lanes := width / 2
	r.rowRender.SetDisplayLanes(lanes)
}

// MaxLanesInRange returns the maximum lane used in a range of commits
func (r *Renderer) MaxLanesInRange(start, end int) int {
	if start < 0 {
		start = 0
	}
	if end > len(r.commits) {
		end = len(r.commits)
	}

	maxLane := 0
	for i := start; i < end; i++ {
		if lane := r.layout.MaxLaneAt(i); lane > maxLane {
			maxLane = lane
		}
	}
	return maxLane
}

// WidthForRange returns the graph width needed for a range of commits
func (r *Renderer) WidthForRange(start, end int) int {
	maxLane := r.MaxLanesInRange(start, end)
	return (maxLane + 1) * 2 // +1 because lanes are 0-indexed
}

// RenderGraphCell returns the graph portion for commit at index
func (r *Renderer) RenderGraphCell(i int) string {
	if i < 0 || i >= len(r.commits) {
		return strings.Repeat(" ", r.Width())
	}
	return r.rowRender.RenderRow(i)
}

// RenderGraphCellDimmed returns a dimmed graph portion for commit at index
func (r *Renderer) RenderGraphCellDimmed(i int) string {
	if i < 0 || i >= len(r.commits) {
		return strings.Repeat(" ", r.Width())
	}
	return r.rowRender.RenderRowDimmed(i)
}

// badge is one label in front of a commit message: a branch group or a tag.
type badge struct {
	label string
	style lipgloss.Style
}

// RenderBadges returns the commit's branch and tag labels, at most maxWidth
// cells wide including the trailing space. Badges that don't fit collapse into
// a "+N" count, so a commit with many refs still leaves room for its message.
func (r *Renderer) RenderBadges(c domain.Commit, maxWidth int) string {
	badges := append(r.branchBadges(c), tagBadges(c)...)
	var b strings.Builder
	used := 0
	for i, bd := range badges {
		rest := len(badges) - i - 1
		reserve := 0
		if rest > 0 {
			reserve = len(fmt.Sprintf("+%d ", rest))
		}
		label := bd.label
		if used+text.Width(label)+1+reserve > maxWidth {
			if i > 0 {
				b.WriteString(MoreBadgeStyle.Render(fmt.Sprintf("+%d", len(badges)-i)) + " ")
				break
			}
			room := maxWidth - 1 - reserve
			if room < 1 {
				return ""
			}
			label = text.Truncate(label, room)
		}
		b.WriteString(bd.style.Render(label) + " ")
		used += text.Width(label) + 1
	}
	return b.String()
}

// branchBadges groups a commit's branch refs by name, so a local branch and
// its remote copies share one badge ("main | origin"). Local branches come
// first, then remote-only ones, each sorted by name, so the order is stable
// across reloads.
func (r *Renderer) branchBadges(c domain.Commit) []badge {
	type group struct {
		local   bool
		remotes []string
	}
	groups := make(map[string]*group)
	for _, ref := range c.BranchRefs {
		name, remote := ref, ""
		if r.remoteRefs[ref] {
			remote, name, _ = strings.Cut(ref, "/")
		}
		g := groups[name]
		if g == nil {
			g = &group{}
			groups[name] = g
		}
		if remote == "" {
			g.local = true
		} else {
			g.remotes = append(g.remotes, remote)
		}
	}

	names := slices.Collect(maps.Keys(groups))
	slices.SortFunc(names, func(a, b string) int {
		// false sorts before true: local groups first
		return cmp.Or(cmp.Compare(btoi(!groups[a].local), btoi(!groups[b].local)), cmp.Compare(a, b))
	})

	badges := make([]badge, 0, len(names))
	for _, name := range names {
		g := groups[name]
		slices.Sort(g.remotes)
		switch {
		case g.local && len(g.remotes) > 0:
			badges = append(badges, badge{name + " | " + strings.Join(g.remotes, ", "), r.localBadgeStyle(name)})
		case g.local:
			badges = append(badges, badge{name, r.localBadgeStyle(name)})
		default:
			badges = append(badges, badge{g.remotes[0] + "/" + name, OriginBadgeStyle})
		}
	}
	return badges
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// localBadgeStyle colours a local branch badge with its lane colour.
func (r *Renderer) localBadgeStyle(name string) lipgloss.Style {
	color := r.colors.ForBranch(name)
	return BadgeStyle.Background(color.GetForeground()).Foreground(lipgloss.Color("0"))
}

// tagBadges returns the commit's tags as "<name>" labels.
func tagBadges(c domain.Commit) []badge {
	badges := make([]badge, 0, len(c.Tags))
	for _, tag := range c.Tags {
		badges = append(badges, badge{"<" + tag + ">", TagBadgeStyle})
	}
	return badges
}

// RenderContinuation returns continuation lines for expanded row areas
func (r *Renderer) RenderContinuation(i int) string {
	if i < 0 || i >= len(r.commits) {
		return strings.Repeat(" ", r.Width())
	}
	return r.rowRender.RenderContinuation(i)
}

func (r *Renderer) isHead(hash string) bool {
	return hash == r.head || strings.HasPrefix(hash, r.head) || strings.HasPrefix(r.head, hash)
}

func (r *Renderer) isBranchTip(hash string) bool {
	return r.branchTips[hash]
}
