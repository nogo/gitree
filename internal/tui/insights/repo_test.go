package insights

import (
	"errors"
	"testing"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

// demoRepo is newest first:
//
//	m3 (main)        merge of f2
//	f2 (feature)     on feature, merged into main
//	x1 (wip)         off m1, never merged, old
//	m2 <v1.1>        on main
//	m1 <v1.0>
//	m0
func demoRepo() *domain.Repository {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 12, 0, 0, 0, time.UTC) }
	return &domain.Repository{
		HEAD: "main",
		Commits: []domain.Commit{
			{Hash: "m3", Author: "Alice", Email: "a", Date: day(20), Parents: []string{"m2", "f2"}},
			{Hash: "f2", Author: "Bob", Email: "b", Date: day(15), Parents: []string{"m2"}},
			{Hash: "x1", Author: "Carol", Email: "c", Date: day(3), Parents: []string{"m1"}},
			{Hash: "m2", Author: "Alice", Email: "a", Date: day(10), Parents: []string{"m1"}, Tags: []string{"v1.1"}},
			{Hash: "m1", Author: "Alice", Email: "a", Date: day(2), Parents: []string{"m0"}, Tags: []string{"v1.0"}},
			{Hash: "m0", Author: "Alice", Email: "a", Date: day(1)},
		},
		Branches: []domain.Branch{
			{Name: "main", HeadHash: "m3"},
			{Name: "feature", HeadHash: "f2"},
			{Name: "wip", HeadHash: "x1"},
			{Name: "origin/main", HeadHash: "m2", IsRemote: true},
		},
	}
}

func TestComputeBranches(t *testing.T) {
	repo := demoRepo()
	// The newest commit is Jan 20; a branch idle 90 days before that is stale.
	repo.Commits = append(repo.Commits, domain.Commit{Hash: "old", Date: time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)})
	repo.Branches = append(repo.Branches, domain.Branch{Name: "ancient", HeadHash: "old"})
	r := ComputeRepoData(repo, domain.TreeSummary{}, nil, time.Now()).Branches

	if r.Base != "main" || r.Local != 4 || r.Remote != 1 || r.Merged != 2 || r.Stale != 1 {
		t.Fatalf("totals: %+v", r)
	}
	want := []BranchHealth{
		{Name: "feature", Ahead: 0, Behind: 1, Merged: true},     // lacks only the merge m3
		{Name: "origin/main", Ahead: 0, Behind: 2, Merged: true}, // lacks f2 and m3
		{Name: "wip", Ahead: 1, Behind: 3, Merged: false},        // has x1; lacks m2 f2 m3
		{Name: "ancient", Ahead: 1, Behind: 5, Stale: true},      // unrelated history
	}
	if len(r.Rows) != len(want) {
		t.Fatalf("rows: %+v", r.Rows)
	}
	for i, w := range want {
		g := r.Rows[i]
		if g.Name != w.Name || g.Ahead != w.Ahead || g.Behind != w.Behind || g.Merged != w.Merged || g.Stale != w.Stale {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestBaseBranch(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	commits := []domain.Commit{{Hash: "new", Date: day(9)}, {Hash: "old", Date: day(1)}}
	tests := []struct {
		name     string
		head     string
		branches []domain.Branch
		want     string
	}{
		{"local main", "dev", []domain.Branch{{Name: "dev"}, {Name: "main"}}, "main"},
		{"origin twin is newer", "main", []domain.Branch{{Name: "main", HeadHash: "old"}, {Name: "origin/main", HeadHash: "new"}}, "origin/main"},
		{"local is newer", "main", []domain.Branch{{Name: "main", HeadHash: "new"}, {Name: "origin/main", HeadHash: "old"}}, "main"},
		{"master before HEAD", "dev", []domain.Branch{{Name: "dev"}, {Name: "origin/master"}}, "origin/master"},
		{"checked-out branch", "trunk", []domain.Branch{{Name: "trunk"}, {Name: "dev"}}, "trunk"},
		{"detached, nothing known", "abc1234", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &domain.Repository{HEAD: tt.head, Commits: commits, Branches: tt.branches}
			if got := baseBranch(newHistory(commits), repo); got != tt.want {
				t.Errorf("base = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestComputeReleases(t *testing.T) {
	r := ComputeRepoData(demoRepo(), domain.TreeSummary{}, nil, time.Now()).Releases
	if len(r.Rows) != 2 {
		t.Fatalf("rows: %+v", r.Rows)
	}
	if got := r.Rows[0]; got.Tag != "v1.1" || got.Commits != 1 || got.Gap != 8*24*time.Hour {
		t.Errorf("v1.1 = %+v, want 1 commit, 8 days after v1.0", got)
	}
	if got := r.Rows[1]; got.Tag != "v1.0" || got.Commits != 2 || got.Gap != 0 {
		t.Errorf("v1.0 = %+v, want its 2 commits and no gap", got)
	}
	if r.Since != "v1.1" || r.Unreleased != 2 {
		t.Errorf("unreleased = %d since %q, want 2 since v1.1", r.Unreleased, r.Since)
	}
}

func TestComputeOverview(t *testing.T) {
	treeErr := errors.New("no HEAD")
	o := ComputeRepoData(demoRepo(), domain.TreeSummary{}, treeErr, time.Now()).Overview
	if o.Commits != 6 || o.Authors != 3 || o.Tags != 2 || o.LocalBranches != 3 || o.Remotes != 1 {
		t.Errorf("counts: %+v", o)
	}
	if o.FirstCommit.Day() != 1 || o.LastCommit.Day() != 20 || o.LastAuthor != "Alice" || o.TreeErr != treeErr {
		t.Errorf("dates: %+v", o)
	}
}
