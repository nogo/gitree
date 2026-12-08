package git

import (
	"cmp"
	"errors"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/nogo/gitree/internal/domain"
)

// languages names common file extensions. An extension not listed here is
// shown as itself, so nothing is hidden, only unnamed.
var languages = map[string]string{
	".go": "Go", ".rs": "Rust", ".py": "Python", ".rb": "Ruby", ".php": "PHP",
	".java": "Java", ".kt": "Kotlin", ".scala": "Scala", ".cs": "C#", ".swift": "Swift",
	".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".hpp": "C++",
	".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".ts": "TypeScript", ".tsx": "TypeScript", ".vue": "Vue", ".svelte": "Svelte",
	".html": "HTML", ".css": "CSS", ".scss": "CSS", ".dart": "Dart", ".lua": "Lua",
	".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".hs": "Haskell", ".clj": "Clojure",
	".sh": "Shell", ".bash": "Shell", ".zsh": "Shell", ".ps1": "PowerShell",
	".tf": "Terraform", ".hcl": "HCL", ".sql": "SQL", ".proto": "Protobuf",
	".yaml": "YAML", ".yml": "YAML", ".json": "JSON", ".toml": "TOML", ".xml": "XML",
	".md": "Markdown", ".rst": "reStructuredText",
}

// vendored directories hold other people's code; counting them would make
// kubernetes look like a project mostly about its dependencies.
var vendored = []string{"vendor", "node_modules", "third_party"}

// codeOwnersPaths are where GitHub and GitLab look for CODEOWNERS.
var codeOwnersPaths = []string{"CODEOWNERS", ".github/CODEOWNERS", "docs/CODEOWNERS", ".gitlab/CODEOWNERS"}

// LoadTreeSummary walks the tree at HEAD once. It reads tree objects only,
// never file contents, so it costs about one tree object per directory.
// Its error is shown on the Overview page; go-git may quote repository text
// in it, so it is cleaned like any other.
func (r *Reader) LoadTreeSummary(repoPath string) (sum domain.TreeSummary, err error) {
	defer func() {
		if err != nil {
			err = errors.New(line(err.Error()))
		}
	}()
	repo, done, err := openRepo(repoPath, walkCache)
	if err != nil {
		return sum, err
	}
	defer done()
	head, err := repo.Head()
	if err != nil {
		return sum, err
	}
	commit, err := repo.CommitObject(head.Hash())
	if err != nil {
		return sum, err
	}
	tree, err := commit.Tree()
	if err != nil {
		return sum, err
	}

	langs := map[string]int{}
	dirs := map[string]int{}
	walker := object.NewTreeWalker(tree, true, nil)
	// Names are only counted and cleaned by line, never written to disk, so
	// a hostile name must not abort the walk.
	walker.SkipPathValidation()
	defer walker.Close()
	for {
		name, entry, err := walker.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return sum, err
		}
		if !entry.Mode.IsFile() {
			continue // directories, submodules
		}
		addFile(&sum, langs, dirs, line(name))
	}
	sum.Languages = ranked(langs)
	sum.Dirs = ranked(dirs)
	return sum, nil
}

// addFile counts the file at name into sum and the language and directory counts.
func addFile(sum *domain.TreeSummary, langs, dirs map[string]int, name string) {
	sum.Files++
	top, _, nested := strings.Cut(name, "/")
	if nested {
		dirs[top]++
	} else if sum.Readme == "" && strings.HasPrefix(strings.ToUpper(top), "README") {
		sum.Readme = top
	}
	if sum.CodeOwners == "" && slices.Contains(codeOwnersPaths, name) {
		sum.CodeOwners = name
	}
	// A dotfile like .gitignore has no extension, only a name.
	if ext := strings.ToLower(path.Ext(name)); ext != "" && ext != path.Base(name) && !isVendored(name) {
		langs[cmp.Or(languages[ext], ext)]++
	}
}

func isVendored(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if slices.Contains(vendored, part) {
			return true
		}
	}
	return false
}

// ranked sorts counts most first, then by name so equal counts keep a stable order.
func ranked(counts map[string]int) []domain.Count {
	out := make([]domain.Count, 0, len(counts))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, domain.Count{Name: name, N: counts[name]})
	}
	slices.SortStableFunc(out, func(a, b domain.Count) int { return cmp.Compare(b.N, a.N) })
	return out
}
