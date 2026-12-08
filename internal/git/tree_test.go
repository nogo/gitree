package git

import (
	"reflect"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/nogo/gitree/internal/domain"
)

func TestLoadTreeSummary(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, _ := repo.Worktree()
	for _, f := range []string{"README.md", ".gitignore", "go.mod", "cmd/a.go", "cmd/b.go", "internal/c.go", "web/app.ts", ".github/CODEOWNERS", "vendor/lib/x.go"} {
		writeFile(t, dir, f, "x\n")
	}
	if err := wt.AddGlob("."); err != nil {
		t.Fatal(err)
	}
	sig := &object.Signature{Name: "A", Email: "a@example.com", When: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}
	if _, err := wt.Commit("init", &git.CommitOptions{Author: sig}); err != nil {
		t.Fatal(err)
	}

	got, err := NewReader().LoadTreeSummary(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.TreeSummary{
		Files: 9,
		// vendor/ is left out of languages; go.mod has the extension .mod
		Languages:  []domain.Count{{Name: "Go", N: 3}, {Name: ".mod", N: 1}, {Name: "Markdown", N: 1}, {Name: "TypeScript", N: 1}},
		Dirs:       []domain.Count{{Name: "cmd", N: 2}, {Name: ".github", N: 1}, {Name: "internal", N: 1}, {Name: "vendor", N: 1}, {Name: "web", N: 1}},
		Readme:     "README.md",
		CodeOwners: ".github/CODEOWNERS",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}
