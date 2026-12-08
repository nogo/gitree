package filtering

import (
	"reflect"
	"testing"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

// testRepo builds this history, newest first:
//
//	f5        feature head (Bob)
//	m4        main head, merges m2 and f3 (Alice)
//	h6        hotfix head (Bob)
//	f3        tagged v1.0 (Bob)
//	m2        (alice, other email casing)
//	m1        root, tagged v0.1 (Alice)
func testRepo() *domain.Repository {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 12, 0, 0, 0, time.UTC) }
	return &domain.Repository{
		Commits: []domain.Commit{
			{Hash: "f5", Author: "Bob", Email: "bob@example.com", Date: day(6), Parents: []string{"f3"}},
			{Hash: "m4", Author: "Alice", Email: "alice@example.com", Date: day(5), Parents: []string{"m2", "f3"}},
			{Hash: "h6", Author: "Bob", Email: "bob@example.com", Date: day(4), Parents: []string{"m1"}},
			{Hash: "f3", Author: "Bob", Email: "bob@example.com", Date: day(3), Parents: []string{"m1"}, Tags: []string{"v1.0"}},
			{Hash: "m2", Author: "Alice", Email: "Alice@Example.com", Date: day(2), Parents: []string{"m1"}},
			{Hash: "m1", Author: "Alice", Email: "alice@example.com", Date: day(1), Tags: []string{"v0.1"}},
		},
		Branches: []domain.Branch{
			{Name: "main", HeadHash: "m4"},
			{Name: "feature", HeadHash: "f5"},
			{Name: "hotfix", HeadHash: "h6"},
		},
	}
}

func hashes(commits []domain.Commit) []string {
	out := []string{}
	for _, c := range commits {
		out = append(out, c.Hash)
	}
	return out
}

func assertResult(t *testing.T, got Result, wantHashes []string, wantFiltered bool) {
	t.Helper()
	if h := hashes(got.Commits); !reflect.DeepEqual(h, wantHashes) {
		t.Errorf("commits = %v, want %v", h, wantHashes)
	}
	if got.IsFiltered != wantFiltered {
		t.Errorf("IsFiltered = %v, want %v", got.IsFiltered, wantFiltered)
	}
}

var allHashes = []string{"f5", "m4", "h6", "f3", "m2", "m1"}

func TestApplyFilters_NoFilterReturnsAllCommits(t *testing.T) {
	m := New(testRepo())
	assertResult(t, m.ApplyFilters(), allHashes, false)
}

func TestApplyFilters_Branch(t *testing.T) {
	tests := []struct {
		name     string
		branches []string
		want     []string
	}{
		{"merge commit pulls in both parents' history", []string{"main"}, []string{"m4", "f3", "m2", "m1"}},
		{"side branch reaches only its own ancestors", []string{"hotfix"}, []string{"h6", "m1"}},
		{"several branches are a union in history order", []string{"feature", "hotfix"}, []string{"f5", "h6", "f3", "m1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := New(testRepo())
			for _, b := range []string{"main", "feature", "hotfix"} {
				m.BranchFilter().SetSelected(b, false)
			}
			for _, b := range tc.branches {
				m.BranchFilter().SetSelected(b, true)
			}
			assertResult(t, m.ApplyFilters(), tc.want, true)
		})
	}
}

func TestApplyFilters_NoBranchCheckedMeansNoFilter(t *testing.T) {
	m := New(testRepo())
	m.SetBranchFilter("main")
	m.BranchFilter().SetSelected("main", false)
	assertResult(t, m.ApplyFilters(), allHashes, false)
	if m.BranchFilterActive() {
		t.Error("branch filter active with nothing checked")
	}
}

func TestApplyFilters_TagShowsTaggedCommitAndAncestors(t *testing.T) {
	m := New(testRepo())
	m.SetTagFilter("v1.0")
	assertResult(t, m.ApplyFilters(), []string{"f3", "m1"}, true)
}

func TestApplyFilters_AuthorMatchesEmailCaseInsensitively(t *testing.T) {
	m := New(testRepo())
	m.SetAuthorFilter("alice")
	// m2 has "Alice@Example.com" and still matches.
	assertResult(t, m.ApplyFilters(), []string{"m4", "m2", "m1"}, true)
}

func TestApplyFilters_TimeRangeIncludesStartExcludesEnd(t *testing.T) {
	m := New(testRepo())
	start := time.Date(2026, 1, 3, 12, 0, 0, 0, time.UTC) // f3's date exactly
	end := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)   // m4's date exactly
	m.SetTimeFilter(start, end, true)
	assertResult(t, m.ApplyFilters(), []string{"h6", "f3"}, true)
}

func TestApplyFilters_FiltersCombineAsIntersection(t *testing.T) {
	m := New(testRepo())
	m.SetBranchFilter("main")
	m.SetAuthorFilter("bob")
	assertResult(t, m.ApplyFilters(), []string{"f3"}, true)
}

func TestSetFilterByName_NoMatchKeepsEverything(t *testing.T) {
	m := New(testRepo())
	m.SetBranchFilter("nope")
	m.SetAuthorFilter("nope")
	m.SetTagFilter("nope")
	assertResult(t, m.ApplyFilters(), allHashes, false)
}

func TestSetBranchFilter_MatchesPartialNameCaseInsensitively(t *testing.T) {
	m := New(testRepo())
	m.SetBranchFilter("HOT")
	assertResult(t, m.ApplyFilters(), []string{"h6", "m1"}, true)
}

func TestFilterActive_FollowsSelection(t *testing.T) {
	m := New(testRepo())
	if m.BranchFilterActive() || m.AuthorFilterActive() || m.TagFilterActive() {
		t.Fatal("a filter is active on a fresh manager")
	}
	m.SetBranchFilter("main")
	m.SetAuthorFilter("bob")
	m.SetTagFilter("v1.0")
	if !m.BranchFilterActive() || !m.AuthorFilterActive() || !m.TagFilterActive() {
		t.Fatal("a filter with a narrowed selection reports inactive")
	}
}

func TestReset_ClearsEveryFilter(t *testing.T) {
	m := New(testRepo())
	m.SetBranchFilter("main")
	m.SetAuthorFilter("bob")
	m.SetTagFilter("v1.0")
	m.SetTimeFilter(time.Time{}, time.Now(), true)

	m.Reset()

	assertResult(t, m.ApplyFilters(), allHashes, false)
	if m.BranchFilterActive() || m.AuthorFilterActive() || m.TagFilterActive() || m.TimeFilterActive() {
		t.Error("an active flag survived Reset")
	}
}
