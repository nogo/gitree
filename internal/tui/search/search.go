// Package search finds the commits that match the free text of the query
// line and keeps the current match, so n/N can jump between them. It never
// hides a commit: filtering is the query's qualifiers' job.
package search

import (
	"strings"

	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

type Search struct {
	terms        []string // as typed; every term must match
	matches      []int    // indices into commits
	currentMatch int      // index into matches (-1 if no matches)
}

func New() Search {
	return Search{currentMatch: -1}
}

// SetTerms replaces the search text. Execute runs it.
func (s *Search) SetTerms(terms []string) {
	s.terms = terms
}

// IsActive reports whether there is search text.
func (s Search) IsActive() bool {
	return len(s.terms) > 0
}

// Query returns the search text as one string.
func (s Search) Query() string {
	return strings.Join(s.terms, " ")
}

// Matches returns indices of matching commits
func (s Search) Matches() []int {
	return s.matches
}

// CurrentMatch returns the current match index (-1 if none)
func (s Search) CurrentMatch() int {
	return s.currentMatch
}

// CurrentMatchCommitIndex returns the commit index of the current match
func (s Search) CurrentMatchCommitIndex() int {
	if s.currentMatch >= 0 && s.currentMatch < len(s.matches) {
		return s.matches[s.currentMatch]
	}
	return -1
}

// MatchCount returns the number of matches
func (s Search) MatchCount() int {
	return len(s.matches)
}

// Execute runs the search on the given commits
func (s *Search) Execute(commits []domain.Commit) {
	s.SetMatches(Find(commits, s.terms))
}

// SetMatches installs matches found by Find, e.g. in a background command,
// and makes the first one current.
func (s *Search) SetMatches(matches []int) {
	s.matches = matches
	if len(s.matches) > 0 {
		s.currentMatch = 0
	} else {
		s.currentMatch = -1
	}
}

// NextMatch moves to the next match (wraps around)
func (s *Search) NextMatch() {
	if len(s.matches) == 0 {
		return
	}
	s.currentMatch = (s.currentMatch + 1) % len(s.matches)
}

// PrevMatch moves to the previous match (wraps around)
func (s *Search) PrevMatch() {
	if len(s.matches) == 0 {
		return
	}
	s.currentMatch--
	if s.currentMatch < 0 {
		s.currentMatch = len(s.matches) - 1
	}
}

// Clear resets the search state
func (s *Search) Clear() {
	s.terms = nil
	s.matches = nil
	s.currentMatch = -1
}

// Find returns the indices of the commits whose message or hash contains
// every term, ignoring case. No terms means no matches. It only reads its
// arguments, so it may run in a background command.
func Find(commits []domain.Commit, terms []string) []int {
	if len(terms) == 0 {
		return nil
	}
	lower := make([]string, len(terms))
	for i, t := range terms {
		lower[i] = strings.ToLower(t)
	}
	return searchCommits(commits, lower)
}

// searchCommits finds commits whose message or hash contains every term.
// terms must be lowercase.
func searchCommits(commits []domain.Commit, terms []string) []int {
	var matches []int
	for i, c := range commits {
		if matchesAll(c, terms) {
			matches = append(matches, i)
		}
	}
	return matches
}

func matchesAll(c domain.Commit, terms []string) bool {
	for _, t := range terms {
		// Message is the first line of FullMessage, so FullMessage covers
		// it when it is set.
		msg := c.FullMessage
		if msg == "" {
			msg = c.Message
		}
		if !text.ContainsFold(msg, t) && !strings.HasPrefix(c.Hash, t) {
			return false
		}
	}
	return true
}

// Terms returns the search text, one entry per term.
func (s Search) Terms() []string {
	return s.terms
}
