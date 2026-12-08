package filter

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/nogo/gitree/internal/domain"
)

type AuthorEntry struct {
	Name   string
	Emails []string // all emails used by this author (lowercase)
	Count  int
}

type AuthorFilter struct {
	authors      []AuthorEntry
	selected     map[string]bool // normalized name → selected
	onOpen       map[string]bool // selection when Open ran; Esc restores it
	cursor       int
	scrollOffset int
	width        int
	height       int
}

func NewAuthorFilter(commits []domain.Commit) AuthorFilter {
	// Count commits per author name and collect emails
	authorCounts := make(map[string]int)
	authorEmails := make(map[string]map[string]bool) // name → set of emails

	for _, c := range commits {
		name := normalizeName(c.Author)
		email := strings.ToLower(c.Email)
		authorCounts[name]++
		if authorEmails[name] == nil {
			authorEmails[name] = make(map[string]bool)
		}
		authorEmails[name][email] = true
	}

	// Build sorted author list (by count descending)
	var authors []AuthorEntry
	for name, count := range authorCounts {
		var emails []string
		for email := range authorEmails[name] {
			emails = append(emails, email)
		}
		authors = append(authors, AuthorEntry{
			Name:   name,
			Emails: emails,
			Count:  count,
		})
	}

	slices.SortFunc(authors, func(a, b AuthorEntry) int { return cmp.Compare(b.Count, a.Count) })

	// Initialize selected map
	selected := make(map[string]bool)
	for _, a := range authors {
		selected[a.Name] = false // nothing checked = no filter
	}

	return AuthorFilter{
		authors:  authors,
		selected: selected,
	}
}

// normalizeName normalizes author name for grouping
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// Open prepares the overlay for display. Esc restores the selection as it
// is now; Enter keeps the edits.
func (f *AuthorFilter) Open(w, h int) {
	f.SetSize(w, h)
	f.onOpen = maps.Clone(f.selected)
}

func (f *AuthorFilter) SetSize(w, h int) {
	f.width = w
	f.height = h
}

// maxVisibleItems calculates how many items can be displayed
func (f AuthorFilter) maxVisibleItems() int {
	// Height overhead: title(1) + hint(1) + empty(1) + empty(1) + footer(1) = 5
	// Plus border(2) + padding(2) = 4
	// Plus scroll indicators (2 max)
	// Total overhead = 11
	maxItems := max(f.height-11, 3)
	return maxItems
}

// adjustScroll keeps cursor within visible range
func (f *AuthorFilter) adjustScroll() {
	maxVisible := f.maxVisibleItems()
	if len(f.authors) <= maxVisible {
		f.scrollOffset = 0
		return
	}
	if f.cursor < f.scrollOffset {
		f.scrollOffset = f.cursor
	}
	if f.cursor >= f.scrollOffset+maxVisible {
		f.scrollOffset = f.cursor - maxVisible + 1
	}
}

// Update handles input and returns (updated filter, cmd, done, cancelled)
func (f AuthorFilter) Update(msg tea.Msg) (AuthorFilter, tea.Cmd, bool, bool) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "j", "down":
			if f.cursor < len(f.authors)-1 {
				f.cursor++
				f.adjustScroll()
			}
		case "k", "up":
			if f.cursor > 0 {
				f.cursor--
				f.adjustScroll()
			}
		case " ", "space":
			// Toggle current author
			if f.cursor < len(f.authors) {
				name := f.authors[f.cursor].Name
				f.selected[name] = !f.selected[name]
			}
		case "a":
			// Select all
			for name := range f.selected {
				f.selected[name] = true
			}
		case "n":
			// Select none
			for name := range f.selected {
				f.selected[name] = false
			}
		case "enter":
			return f, nil, true, false // Done, apply filter
		case "esc":
			// Only entries that still exist: a reload may have changed the list.
			for key := range f.selected {
				if was, ok := f.onOpen[key]; ok {
					f.selected[key] = was
				}
			}
			return f, nil, false, true // Cancelled
		}
	}
	return f, nil, false, false
}

func (f AuthorFilter) View() string {
	var lines []string
	lines = append(lines, TitleStyle.Render("Filter authors"))
	lines = append(lines, HintStyle.Render("space=toggle  a=all  n=none  (none checked = no filter)"))
	lines = append(lines, "")

	maxVisible := f.maxVisibleItems()
	totalItems := len(f.authors)

	// Show "more above" indicator
	if f.scrollOffset > 0 {
		lines = append(lines, HintStyle.Render(fmt.Sprintf("  ↑ %d more", f.scrollOffset)))
	}

	// Calculate visible range
	endIdx := min(f.scrollOffset+maxVisible, totalItems)

	for i := f.scrollOffset; i < endIdx; i++ {
		a := f.authors[i]
		checkbox := UncheckedStyle.Render("[ ]")
		if f.selected[a.Name] {
			checkbox = CheckedStyle.Render("[x]")
		}

		// Use display name (capitalize first letter of each word)
		displayName := strings.Title(a.Name)
		label := fmt.Sprintf("%s (%d)", displayName, a.Count)

		line := fmt.Sprintf("  %s %s", checkbox, label)
		if i == f.cursor {
			line = fmt.Sprintf("> %s %s", checkbox, label)
			line = SelectedStyle.Render(line)
		}
		lines = append(lines, line)
	}

	// Show "more below" indicator
	if endIdx < totalItems {
		lines = append(lines, HintStyle.Render(fmt.Sprintf("  ↓ %d more", totalItems-endIdx)))
	}

	lines = append(lines, "")
	lines = append(lines, HintStyle.Render("[Enter] Apply  [Esc] Cancel"))

	content := strings.Join(lines, "\n")

	// Calculate inner dimensions
	innerWidth := overlayWidth(f.width)

	return lipgloss.Place(
		f.width, f.height,
		lipgloss.Center, lipgloss.Center,
		FilterStyle.Width(innerWidth).Render(content),
	)
}

func (f AuthorFilter) SelectedEmails() []string {
	var result []string
	for _, a := range f.authors {
		if f.selected[a.Name] {
			result = append(result, a.Emails...)
		}
	}
	return result
}

// HasSelection reports whether any author is checked. Nothing checked means
// no author filter, the same rule as the tag filter.
func (f AuthorFilter) HasSelection() bool {
	for _, selected := range f.selected {
		if selected {
			return true
		}
	}
	return false
}

// Reset unchecks every author, which turns the filter off
func (f *AuthorFilter) Reset() {
	for name := range f.selected {
		f.selected[name] = false
	}
}

// UpdateAuthors updates the author list (e.g., after repo refresh)
func (f *AuthorFilter) UpdateAuthors(commits []domain.Commit) {
	// Count commits per author name and collect emails
	authorCounts := make(map[string]int)
	authorEmails := make(map[string]map[string]bool)

	for _, c := range commits {
		name := normalizeName(c.Author)
		email := strings.ToLower(c.Email)
		authorCounts[name]++
		if authorEmails[name] == nil {
			authorEmails[name] = make(map[string]bool)
		}
		authorEmails[name][email] = true
	}

	// Build sorted author list
	var authors []AuthorEntry
	for name, count := range authorCounts {
		var emails []string
		for email := range authorEmails[name] {
			emails = append(emails, email)
		}
		authors = append(authors, AuthorEntry{
			Name:   name,
			Emails: emails,
			Count:  count,
		})
	}

	slices.SortFunc(authors, func(a, b AuthorEntry) int { return cmp.Compare(b.Count, a.Count) })

	f.authors = authors

	// New authors start unchecked, so an active filter stays as narrow as it was
	for _, a := range authors {
		if _, exists := f.selected[a.Name]; !exists {
			f.selected[a.Name] = false
		}
	}

	// Remove authors that no longer exist
	authorSet := make(map[string]bool)
	for _, a := range authors {
		authorSet[a.Name] = true
	}
	for name := range f.selected {
		if !authorSet[name] {
			delete(f.selected, name)
		}
	}

	// Clamp cursor
	if f.cursor >= len(f.authors) {
		f.cursor = len(f.authors) - 1
	}
	if f.cursor < 0 {
		f.cursor = 0
	}
}

// SelectedCount returns the number of selected authors
func (f AuthorFilter) SelectedCount() int {
	count := 0
	for _, selected := range f.selected {
		if selected {
			count++
		}
	}
	return count
}

// TotalCount returns the total number of authors
func (f AuthorFilter) TotalCount() int {
	return len(f.authors)
}

// SelectNone deselects all authors
func (f *AuthorFilter) SelectNone() {
	for name := range f.selected {
		f.selected[name] = false
	}
}

// SelectMatching selects authors whose name contains the given string (case-insensitive)
func (f *AuthorFilter) SelectMatching(name string) {
	name = strings.ToLower(name)
	for _, a := range f.authors {
		if strings.Contains(a.Name, name) {
			f.selected[a.Name] = true
		}
	}
}

// HasMatching returns true if any author matches the given name
func (f AuthorFilter) HasMatching(name string) bool {
	name = strings.ToLower(name)
	for _, a := range f.authors {
		if strings.Contains(a.Name, name) {
			return true
		}
	}
	return false
}
