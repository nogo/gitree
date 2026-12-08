package graph

import (
	"testing"

	"github.com/nogo/gitree/internal/domain"
)

func TestRenderBadges(t *testing.T) {
	branches := []domain.Branch{
		{Name: "main"},
		{Name: "feature/pay"},
		{Name: "origin/main", IsRemote: true},
		{Name: "origin/feature/pay", IsRemote: true},
		{Name: "origin/fix/auth", IsRemote: true},
		{Name: "upstream/main", IsRemote: true},
	}
	r := NewRenderer(nil, branches, "")

	tests := []struct {
		name     string
		refs     []string
		tags     []string
		maxWidth int
		want     string
	}{
		{"local with slash merges with its remote", []string{"feature/pay", "origin/feature/pay"}, nil, 80, "feature/pay | origin "},
		{"remote-only keeps its prefix", []string{"origin/fix/auth"}, nil, 80, "origin/fix/auth "},
		{"remotes are sorted", []string{"upstream/main", "main", "origin/main"}, nil, 80, "main | origin, upstream "},
		{"local before remote-only, by name", []string{"origin/fix/auth", "main", "feature/pay"}, nil, 80, "feature/pay main origin/fix/auth "},
		{"tags follow branches", []string{"main"}, []string{"v1"}, 80, "main <v1> "},
		{"overflow collapses into a count", []string{"main", "feature/pay"}, []string{"v1"}, 16, "feature/pay +2 "},
		{"a single long badge is truncated", []string{"feature/pay", "origin/feature/pay"}, nil, 10, "feature/… "},
		{"no room renders nothing", []string{"main"}, nil, 1, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := stripAnsi(r.RenderBadges(domain.Commit{BranchRefs: tc.refs, Tags: tc.tags}, tc.maxWidth))
			if got != tc.want {
				t.Errorf("RenderBadges() = %q, want %q", got, tc.want)
			}
		})
	}
}

// The badge order must not depend on map iteration, or every reload reshuffles it.
func TestRenderBadges_StableOrder(t *testing.T) {
	r := NewRenderer(nil, []domain.Branch{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}, "")
	c := domain.Commit{BranchRefs: []string{"d", "b", "a", "c"}}
	first := r.RenderBadges(c, 80)
	for range 50 {
		if got := r.RenderBadges(c, 80); got != first {
			t.Fatalf("order changed: %q then %q", stripAnsi(first), stripAnsi(got))
		}
	}
}
