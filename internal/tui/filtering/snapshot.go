package filtering

import (
	"slices"
	"strings"
	"sync"

	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/query"
)

// memoSize bounds the remembered branch and tag walks. One walk is a bool
// per commit (160 KB on 164k commits), so the memo stays under 2 MB.
const memoSize = 8

// Snapshot applies queries to one loaded repository. It may run in a
// background command: the repository is never changed after loading, and
// the lazily built commit index and the walk memo sit behind a mutex. A
// reload makes a new snapshot, so a slow apply on the old one can't mix
// two histories.
type Snapshot struct {
	repo *domain.Repository

	mu   sync.Mutex
	pos  map[string]int // commit hash → index in repo.Commits, built on first walk
	memo []walk         // most recent last
}

// walk is the commits reachable from the heads a set of word parts matched.
type walk struct {
	key  string
	seen []bool // by index in repo.Commits
}

// NewSnapshot wraps a loaded repository.
func NewSnapshot(repo *domain.Repository) *Snapshot {
	return &Snapshot{repo: repo}
}

// Apply returns the commits q's qualifiers keep. A commit stays when every
// qualifier keeps it and no -qualifier matches it. Different qualifiers
// intersect; values of one qualifier are a union. A value that matches
// nothing leaves no commits, so a typo shows as 0 commits instead of
// silently showing everything.
func (s *Snapshot) Apply(q query.Query) Result {
	keepIf := s.predicates(q.Filter)
	hideIf := s.predicates(q.Not)
	commits := s.repo.Commits
	if len(keepIf) > 0 || len(hideIf) > 0 {
		var kept []domain.Commit
		for i, c := range commits {
			if all(keepIf, i, c) && !anyOf(hideIf, i, c) {
				kept = append(kept, c)
			}
		}
		commits = kept
	}
	return Result{Commits: commits, IsFiltered: q.IsFiltered()}
}

// predicate tests the commit at index i of the repository.
type predicate func(i int, c domain.Commit) bool

func all(ps []predicate, i int, c domain.Commit) bool {
	for _, p := range ps {
		if !p(i, c) {
			return false
		}
	}
	return true
}

func anyOf(ps []predicate, i int, c domain.Commit) bool {
	for _, p := range ps {
		if p(i, c) {
			return true
		}
	}
	return false
}

// predicates returns one test per qualifier in f. Branch and tag match the
// matching heads and their ancestors.
func (s *Snapshot) predicates(f query.Filter) []predicate {
	var out []predicate
	inWalk := func(seen []bool) predicate {
		return func(i int, _ domain.Commit) bool { return seen[i] }
	}
	if parts := lower(f.Branches); len(parts) > 0 {
		out = append(out, inWalk(s.walk("branch", parts, func() []string {
			var heads []string
			for _, b := range s.repo.Branches {
				if containsAny(b.Name, parts) {
					heads = append(heads, b.HeadHash)
				}
			}
			return heads
		})))
	}
	if parts := lower(f.Tags); len(parts) > 0 {
		out = append(out, inWalk(s.walk("tag", parts, func() []string {
			var heads []string
			for _, c := range s.repo.Commits {
				if anyContains(c.Tags, parts) {
					heads = append(heads, c.Hash)
				}
			}
			return heads
		})))
	}
	if parts := lower(f.Authors); len(parts) > 0 {
		out = append(out, func(_ int, c domain.Commit) bool {
			return containsAny(c.Author, parts) || containsAny(c.Email, parts)
		})
	}
	if d := f.Date; d != nil {
		out = append(out, func(_ int, c domain.Commit) bool {
			return (d.Start.IsZero() || !c.Date.Before(d.Start)) &&
				(d.End.IsZero() || c.Date.Before(d.End))
		})
	}
	return out
}

// walk returns which commits are reachable from heads(), remembering the
// answer for the same kind and parts: while typing, the branch part of a
// query stays the same and only the cheap author or date part changes.
func (s *Snapshot) walk(kind string, parts []string, heads func() []string) []bool {
	sorted := slices.Sorted(slices.Values(parts))
	key := kind + "\x00" + strings.Join(sorted, "\x00")

	s.mu.Lock()
	defer s.mu.Unlock()
	for i, w := range s.memo {
		if w.key == key {
			s.memo = append(slices.Delete(s.memo, i, i+1), w)
			return w.seen
		}
	}
	if s.pos == nil {
		s.pos = make(map[string]int, len(s.repo.Commits))
		for i, c := range s.repo.Commits {
			s.pos[c.Hash] = i
		}
	}
	seen := reachable(s.repo.Commits, s.pos, heads())
	if len(s.memo) == memoSize {
		s.memo = slices.Delete(s.memo, 0, 1)
	}
	s.memo = append(s.memo, walk{key, seen})
	return seen
}

// reachable marks heads and all their ancestors.
func reachable(history []domain.Commit, pos map[string]int, heads []string) []bool {
	seen := make([]bool, len(history))
	var queue []int
	push := func(hash string) {
		if i, ok := pos[hash]; ok && !seen[i] {
			seen[i] = true
			queue = append(queue, i)
		}
	}
	for _, h := range heads {
		push(h)
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, p := range history[i].Parents {
			push(p)
		}
	}
	return seen
}
