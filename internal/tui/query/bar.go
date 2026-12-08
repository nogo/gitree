package query

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// Bar is the query line while it is open: a text input with suggestions
// for the last token. Nothing is picked until Up/Down picks one; Enter then
// takes it and applies the line, Tab takes it (or the first) and keeps
// typing. Without a pick Enter applies the line as typed, so "@ali" stays a
// word part instead of turning into the top author. Esc closes the line
// unchanged; Ctrl+W deletes the last token.
type Bar struct {
	input    textinput.Model
	source   Source
	open     bool
	picked   int // index into suggests, -1 = none picked
	offset   int // first suggestion in the visible window
	err      error
	suggests []Suggestion
	now      func() time.Time
}

// NewBar returns a closed query line.
func NewBar() Bar {
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.CharLimit = 300
	return Bar{input: ti, now: time.Now}
}

// SetSource replaces the values suggestions come from.
func (b *Bar) SetSource(s Source) { b.source = s }

// Open shows the line filled with the current query, cursor at the end.
// extra is appended as a new token, e.g. "author:" from the a key.
func (b *Bar) Open(current, extra string) {
	line := current
	if line != "" {
		line += " "
	}
	line += extra
	b.input.SetValue(line)
	b.input.CursorEnd()
	b.input.Focus()
	b.open = true
	b.err = nil
	b.refresh()
}

// IsOpen reports whether the line takes the keys.
func (b Bar) IsOpen() bool { return b.open }

// VisibleSuggestions is how many suggestions show at once; the rest scroll.
const VisibleSuggestions = 6

// Suggestions returns the visible window of completions, the index of the
// picked one in it (-1 = none), the window's first position and the total.
func (b Bar) Suggestions() (window []Suggestion, picked, first, total int) {
	end := min(b.offset+VisibleSuggestions, len(b.suggests))
	picked = -1
	if b.picked >= 0 {
		picked = b.picked - b.offset
	}
	return b.suggests[b.offset:end], picked, b.offset, len(b.suggests)
}

// Err is the last parse error; the line stays open until it is fixed.
func (b Bar) Err() error { return b.err }

// Event tells the caller what a key did to the line.
type Event struct {
	Applied   *Query // Enter closed the line with this valid query
	Cancelled bool   // Esc closed the line
	Changed   bool   // the text changed: filter live after a short pause
}

// Update handles a key.
func (b Bar) Update(msg tea.KeyMsg) (Bar, Event, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		b.open = false
		b.input.Blur()
		return b, Event{Cancelled: true}, nil
	case tea.KeyEnter:
		if b.picked >= 0 {
			token := b.suggests[b.picked].Token
			b.take(token)
			if strings.HasSuffix(token, ":") {
				return b, Event{Changed: true}, nil // a qualifier alone: its value comes next
			}
		}
		q, err := Parse(b.input.Value(), b.now())
		if err != nil {
			b.err = err
			return b, Event{}, nil
		}
		b.open = false
		b.input.Blur()
		return b, Event{Applied: &q}, nil
	case tea.KeyTab:
		if len(b.suggests) > 0 {
			b.take(b.suggests[max(b.picked, 0)].Token)
			return b, Event{Changed: true}, nil
		}
		return b, Event{}, nil
	case tea.KeyUp:
		if b.picked >= 0 {
			b.picked-- // back to -1: nothing picked, the line as typed
		}
		b.scroll()
		return b, Event{}, nil
	case tea.KeyDown:
		if b.picked < len(b.suggests)-1 {
			b.picked++
		}
		b.scroll()
		return b, Event{}, nil
	case tea.KeyPgDown:
		b.picked = min(b.picked+VisibleSuggestions, len(b.suggests)-1)
		b.scroll()
		return b, Event{}, nil
	case tea.KeyPgUp:
		b.picked = max(b.picked-VisibleSuggestions, 0)
		if len(b.suggests) == 0 {
			b.picked = -1
		}
		b.scroll()
		return b, Event{}, nil
	}
	before := b.input.Value()
	var cmd tea.Cmd
	b.input, cmd = b.input.Update(msg)
	changed := b.input.Value() != before
	if changed {
		b.err = nil
		b.refresh()
	}
	return b, Event{Changed: changed}, cmd
}

// take replaces the last token with a suggestion.
func (b *Bar) take(token string) {
	b.input.SetValue(ReplaceLast(b.input.Value(), token))
	b.input.CursorEnd()
	b.refresh()
}

// scroll keeps the picked suggestion inside the visible window.
func (b *Bar) scroll() {
	switch {
	case b.picked < 0:
		b.offset = 0
	case b.picked < b.offset:
		b.offset = b.picked
	case b.picked >= b.offset+VisibleSuggestions:
		b.offset = b.picked - VisibleSuggestions + 1
	}
}

func (b *Bar) refresh() {
	b.picked = -1
	b.offset = 0
	line := b.input.Value()
	// Suggest only while typing at the end of the line.
	if b.input.Position() != len([]rune(line)) {
		b.suggests = nil
		return
	}
	b.suggests = b.source.Suggest(line)
}

// View renders the line coloured like the query it holds, with the cursor.
func (b Bar) View() string {
	return "/ " + render([]rune(b.input.Value()), b.input.Position())
}

// Query parses the line as it is now, for live filtering. ok is false while
// the line can't be read, e.g. a half-typed date.
func (b Bar) Query() (q Query, ok bool) {
	q, err := Parse(b.input.Value(), b.now())
	return q, err == nil
}

// Value returns the text as typed.
func (b Bar) Value() string { return strings.TrimSpace(b.input.Value()) }
