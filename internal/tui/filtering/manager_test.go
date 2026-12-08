package filtering

import (
	"reflect"
	"testing"
	"time"

	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/query"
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

// apply parses line as a query line and applies its filters.
func apply(t *testing.T, line string) Result {
	t.Helper()
	q, err := query.Parse(line, time.Date(2026, 1, 7, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	m := New(testRepo())
	m.SetQuery(q)
	return m.ApplyFilters()
}

func TestApplyFilters_NoFilterReturnsAllCommits(t *testing.T) {
	assertResult(t, apply(t, ""), allHashes, false)
}

func TestApplyFilters(t *testing.T) {
	tests := []struct {
		name, line string
		want       []string
	}{
		{"merge commit pulls in both parents' history", "branch:main", []string{"m4", "f3", "m2", "m1"}},
		{"side branch reaches only its own ancestors", "branch:hotfix", []string{"h6", "m1"}},
		{"same qualifier twice is a union in history order", "branch:feature branch:hotfix", []string{"f5", "h6", "f3", "m1"}},
		{"branch matches word parts ignoring case", "#HOT", []string{"h6", "m1"}},
		{"tag shows the tagged commit and its ancestors", "tag:v1.0", []string{"f3", "m1"}},
		{"author matches email case-insensitively", "author:alice@example", []string{"m4", "m2", "m1"}},
		{"author matches a part of the name", "@ali", []string{"m4", "m2", "m1"}},
		{"date includes the start day and ends after the last day", "date:2026-01-03..2026-01-04", []string{"h6", "f3"}},
		{"relative date reaches back from now", "date:3d", []string{"f5", "m4", "h6"}},
		{"different qualifiers intersect", "branch:main author:bob", []string{"f3"}},
		{"no match leaves no commits", "branch:nope", nil},
		{"free text does not filter", "branch:hotfix flaky", []string{"h6", "m1"}},
		{"-author hides an author and keeps everyone else", "-@bob", []string{"m4", "m2", "m1"}},
		{"-author narrows a wide word part", "@e -@bob", []string{"m4", "m2", "m1"}},
		{"-branch is git log main ^hotfix: main minus what hotfix has", "#main -#hotfix", []string{"m4", "f3", "m2"}},
		{"-tag hides the tagged commit and its ancestors", "-<v1.0", []string{"f5", "m4", "h6", "m2"}},
		{"-date hides a range", "-~2026-01-02..2026-01-05", []string{"f5", "m1"}},
		{"two -values each hide", "-@bob -~2026-01-05", []string{"m2", "m1"}},
		{"-value that matches nothing hides nothing", "-#nope", allHashes},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			want := tc.want
			if want == nil {
				want = []string{}
			}
			assertResult(t, apply(t, tc.line), want, true)
		})
	}
}

func TestReset_ClearsEveryFilter(t *testing.T) {
	m := New(testRepo())
	q, _ := query.Parse("branch:main author:bob tag:v1.0 date:2026", time.Now())
	m.SetQuery(q)

	m.Reset()

	assertResult(t, m.ApplyFilters(), allHashes, false)
	if m.Query().IsFiltered() {
		t.Error("a filter survived Reset")
	}
}
