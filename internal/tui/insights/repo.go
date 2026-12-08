package insights

import (
	"cmp"
	"slices"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

// Repository-wide insights: they describe the whole history, not the commits
// a query leaves, because "is this branch merged" has one answer per
// repository. They are computed once per load, in a background command.

// staleAfter is how long a branch can go without a commit before it counts
// as stale, measured back from the newest commit in the repository: in a
// clone last fetched a year ago, not every branch is stale.
const staleAfter = 90 * 24 * time.Hour

// Row limits keep the per-branch and per-tag walks (O(commits) each) bounded
// on repositories with thousands of refs.
const (
	maxBranchRows  = 15
	maxReleaseRows = 10
)

// RepoData is everything the overview and branches pages show.
type RepoData struct {
	Now      time.Time // when it was computed; ages are relative to it
	Overview Overview
	Branches BranchReport
	Releases ReleaseReport
}

// Overview is the orientation card for an unfamiliar repository.
type Overview struct {
	FirstCommit, LastCommit time.Time
	LastAuthor              string
	Commits, Authors        int
	LocalBranches, Remotes  int
	Tags                    int
	HEAD                    string
	Tree                    domain.TreeSummary
	TreeErr                 error // the tree couldn't be read; the rest still shows
}

// BranchReport compares every branch with the base branch.
type BranchReport struct {
	Base          string // the branch others are compared with; empty if none found
	Local, Remote int    // all branches, the base included
	Merged, Stale int    // over the branches other than the base
	Rows          []BranchHealth
}

// BranchHealth is one branch measured against the base branch.
type BranchHealth struct {
	Name          string
	Remote        bool
	LastCommit    time.Time
	Ahead, Behind int  // commits only on the branch, and only on the base
	Merged        bool // the head is in the base's history
	Stale         bool // no commit for staleAfter before the repository's newest
}

// ReleaseReport is the newest tags and what landed since the newest one.
type ReleaseReport struct {
	Rows       []Release
	Unreleased int    // commits on the base after its newest tag
	Since      string // that tag
}

// Release is one tag and the commits it added over the previous tag in its history.
type Release struct {
	Tag     string
	Date    time.Time
	Commits int
	Gap     time.Duration // since the previous tag; 0 for the first
}

// history indexes commits by hash for ancestry walks.
type history struct {
	commits []domain.Commit
	pos     map[string]int
}

func newHistory(commits []domain.Commit) history {
	pos := make(map[string]int, len(commits))
	for i, c := range commits {
		pos[c.Hash] = i
	}
	return history{commits, pos}
}

// reach marks head and its ancestors, not descending into commits stop marks.
// It returns the number of commits marked. stop may be nil.
func (h history) reach(head string, stop []bool) ([]bool, int) {
	seen := make([]bool, len(h.commits))
	n := 0
	var queue []int
	push := func(hash string) {
		if i, ok := h.pos[hash]; ok && !seen[i] && (stop == nil || !stop[i]) {
			seen[i] = true
			n++
			queue = append(queue, i)
		}
	}
	push(head)
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, p := range h.commits[i].Parents {
			push(p)
		}
	}
	return seen, n
}

func (h history) date(hash string) time.Time {
	if i, ok := h.pos[hash]; ok {
		return h.commits[i].Date
	}
	return time.Time{}
}

// ComputeRepoData builds the repository-wide insights. Ages shown are relative to now.
func ComputeRepoData(repo *domain.Repository, tree domain.TreeSummary, treeErr error, now time.Time) RepoData {
	h := newHistory(repo.Commits)
	base := baseBranch(h, repo)
	var baseSeen []bool
	if b := findBranch(repo.Branches, base); b != nil {
		baseSeen, _ = h.reach(b.HeadHash, nil)
	}
	return RepoData{
		Now:      now,
		Overview: computeOverview(repo, tree, treeErr),
		Branches: computeBranches(h, repo, base, baseSeen),
		Releases: computeReleases(h, baseSeen),
	}
}

func computeOverview(repo *domain.Repository, tree domain.TreeSummary, treeErr error) Overview {
	o := Overview{HEAD: repo.HEAD, Commits: len(repo.Commits), Tree: tree, TreeErr: treeErr}
	authors := map[string]struct{}{}
	for _, c := range repo.Commits {
		authors[c.Email] = struct{}{}
		if o.FirstCommit.IsZero() || c.Date.Before(o.FirstCommit) {
			o.FirstCommit = c.Date
		}
		if c.Date.After(o.LastCommit) {
			o.LastCommit, o.LastAuthor = c.Date, c.Author
		}
		o.Tags += len(c.Tags)
	}
	o.Authors = len(authors)
	for _, b := range repo.Branches {
		if b.IsRemote {
			o.Remotes++
		} else {
			o.LocalBranches++
		}
	}
	return o
}

// baseBranch picks the branch others are compared with: main, then master,
// then the checked-out branch. Of a local branch and its origin twin it takes
// the newer head, so a local main left behind doesn't make every remote
// branch look hundreds of commits ahead.
func baseBranch(h history, repo *domain.Repository) string {
	for _, name := range []string{"main", "master"} {
		local, remote := findBranch(repo.Branches, name), findBranch(repo.Branches, "origin/"+name)
		switch {
		case local != nil && remote != nil && h.date(remote.HeadHash).After(h.date(local.HeadHash)):
			return remote.Name
		case local != nil:
			return local.Name
		case remote != nil:
			return remote.Name
		}
	}
	if findBranch(repo.Branches, repo.HEAD) != nil {
		return repo.HEAD
	}
	return ""
}

func findBranch(branches []domain.Branch, name string) *domain.Branch {
	if name == "" {
		return nil
	}
	for i := range branches {
		if branches[i].Name == name {
			return &branches[i]
		}
	}
	return nil
}

func computeBranches(h history, repo *domain.Repository, base string, baseSeen []bool) BranchReport {
	r := BranchReport{Base: base}
	var newest time.Time
	for _, c := range repo.Commits {
		if c.Date.After(newest) {
			newest = c.Date
		}
	}
	rows := make([]BranchHealth, 0, len(repo.Branches))
	for _, b := range repo.Branches {
		if b.IsRemote {
			r.Remote++
		} else {
			r.Local++
		}
		if b.Name == base {
			continue
		}
		row := BranchHealth{Name: b.Name, Remote: b.IsRemote, LastCommit: h.date(b.HeadHash)}
		if i, ok := h.pos[b.HeadHash]; ok && baseSeen != nil {
			row.Merged = baseSeen[i]
		}
		row.Stale = newest.Sub(row.LastCommit) > staleAfter
		r.Merged += btoi(row.Merged)
		r.Stale += btoi(row.Stale)
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b BranchHealth) int { return b.LastCommit.Compare(a.LastCommit) })
	r.Rows = rows[:min(len(rows), maxBranchRows)]
	if baseSeen != nil {
		// Only for the rows shown: behind needs a full walk per branch.
		for i := range r.Rows {
			head := findBranch(repo.Branches, r.Rows[i].Name).HeadHash
			_, r.Rows[i].Ahead = h.reach(head, baseSeen)
			seen, _ := h.reach(head, nil)
			r.Rows[i].Behind = only(baseSeen, seen)
		}
	}
	return r
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// only counts the commits marked in a and not in b.
func only(a, b []bool) int {
	n := 0
	for i := range a {
		if a[i] && !b[i] {
			n++
		}
	}
	return n
}

// tagged is a tag and the index of its commit.
type tagged struct {
	name string
	idx  int
}

// tagsByDate lists every tag, newest commit first.
func tagsByDate(h history) []tagged {
	var tags []tagged
	for i, c := range h.commits {
		for _, t := range c.Tags {
			tags = append(tags, tagged{t, i})
		}
	}
	slices.SortStableFunc(tags, func(a, b tagged) int {
		return cmp.Or(h.commits[b.idx].Date.Compare(h.commits[a.idx].Date), cmp.Compare(b.name, a.name))
	})
	return tags
}

// newestIn returns the newest tag whose commit seen marks, other than the commit at skip.
func newestIn(tags []tagged, seen []bool, skip int) (tagged, bool) {
	for _, t := range tags {
		if seen[t.idx] && t.idx != skip {
			return t, true
		}
	}
	return tagged{}, false
}

// computeReleases measures each of the newest tags against the newest tag in
// its own history, like git describe, so patch tags on release branches
// compare with their own line, not with whatever was tagged before them.
func computeReleases(h history, baseSeen []bool) ReleaseReport {
	tags := tagsByDate(h)
	var r ReleaseReport
	for _, t := range tags[:min(len(tags), maxReleaseRows)] {
		c := h.commits[t.idx]
		seen, n := h.reach(c.Hash, nil)
		rel := Release{Tag: t.name, Date: c.Date, Commits: n}
		if prev, ok := newestIn(tags, seen, t.idx); ok {
			prevSeen, _ := h.reach(h.commits[prev.idx].Hash, nil)
			rel.Commits = only(seen, prevSeen)
			rel.Gap = c.Date.Sub(h.commits[prev.idx].Date)
		}
		r.Rows = append(r.Rows, rel)
	}
	if baseSeen != nil {
		if newest, ok := newestIn(tags, baseSeen, -1); ok {
			tagSeen, _ := h.reach(h.commits[newest.idx].Hash, nil)
			r.Unreleased = only(baseSeen, tagSeen)
			r.Since = newest.name
		}
	}
	return r
}
