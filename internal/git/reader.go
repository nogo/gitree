package git

import (
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/merkletrie"
	"github.com/nogo/gitree/internal/domain"
)

type Reader struct{}

func NewReader() *Reader {
	return &Reader{}
}

func (r *Reader) LoadRepository(path string) (*domain.Repository, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}

	commits, err := r.loadCommitsFromRepo(repo, 0)
	if err != nil {
		return nil, err
	}

	branches, err := r.loadBranchesFromRepo(repo)
	if err != nil {
		return nil, err
	}

	head := ""
	headRef, err := repo.Head()
	if err == nil {
		if headRef.Name().IsBranch() {
			head = headRef.Name().Short()
		} else {
			head = headRef.Hash().String()[:7]
		}
	}

	return &domain.Repository{
		Path:     path,
		Commits:  commits,
		Branches: branches,
		HEAD:     head,
	}, nil
}

func (r *Reader) LoadCommits(path string, limit int) ([]domain.Commit, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	return r.loadCommitsFromRepo(repo, limit)
}

func (r *Reader) loadCommitsFromRepo(repo *git.Repository, limit int) ([]domain.Commit, error) {
	// Build map of branch refs pointing to each commit
	branchRefs := make(map[string][]string)
	branches, _ := repo.Branches()
	branches.ForEach(func(ref *plumbing.Reference) error {
		branchRefs[ref.Hash().String()] = append(branchRefs[ref.Hash().String()], ref.Name().Short())
		return nil
	})

	// Also include remote branches
	refs, _ := repo.References()
	refs.ForEach(func(ref *plumbing.Reference) error {
		if strings.HasPrefix(ref.Name().String(), "refs/remotes/") {
			branchRefs[ref.Hash().String()] = append(branchRefs[ref.Hash().String()], ref.Name().Short())
		}
		return nil
	})

	// Build map of tags pointing to each commit
	tagRefs := loadTagRefs(repo)

	// Load ALL commits from ALL refs in a single traversal - O(commits)
	// Using All: true is efficient regardless of ref count
	logOpts := &git.LogOptions{
		Order: git.LogOrderCommitterTime,
		All:   true,
	}

	iter, err := repo.Log(logOpts)
	if err != nil {
		// Empty repository or other error
		return []domain.Commit{}, nil
	}
	defer iter.Close()

	var commits []domain.Commit
	err = iter.ForEach(func(c *object.Commit) error {
		hash := c.Hash.String()

		parents := make([]string, len(c.ParentHashes))
		for i, p := range c.ParentHashes {
			parents[i] = p.String()
		}

		commits = append(commits, domain.Commit{
			Hash:        hash,
			ShortHash:   hash[:7],
			Author:      c.Author.Name,
			Email:       c.Author.Email,
			Date:        c.Committer.When,
			Message:     firstLine(c.Message),
			FullMessage: c.Message,
			Parents:     parents,
			BranchRefs:  branchRefs[hash],
			Tags:        tagRefs[hash],
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Topological sort: children before parents, with date as tiebreaker
	commits = topoSortCommits(commits)

	// Apply limit if specified
	if limit > 0 && len(commits) > limit {
		commits = commits[:limit]
	}

	return commits, nil
}

// topoSortCommits sorts commits topologically (children before parents)
// with date as secondary sort key for commits at the same level
func topoSortCommits(commits []domain.Commit) []domain.Commit {
	if len(commits) == 0 {
		return commits
	}

	// Build hash -> commit map and hash -> index map
	hashToCommit := make(map[string]*domain.Commit)
	for i := range commits {
		hashToCommit[commits[i].Hash] = &commits[i]
		if len(commits[i].Hash) >= 7 {
			hashToCommit[commits[i].Hash[:7]] = &commits[i]
		}
	}

	// Build child count (in-degree for reverse topo sort)
	childCount := make(map[string]int)
	for i := range commits {
		childCount[commits[i].Hash] = 0
	}
	for i := range commits {
		for _, parentHash := range commits[i].Parents {
			// Find the parent in our commit set
			if _, exists := hashToCommit[parentHash]; exists {
				childCount[parentHash]++
			} else if len(parentHash) >= 7 {
				if _, exists := hashToCommit[parentHash[:7]]; exists {
					childCount[parentHash[:7]]++
				}
			}
		}
	}

	// Find all commits with no children (roots of our view)
	var ready []domain.Commit
	for i := range commits {
		if childCount[commits[i].Hash] == 0 {
			ready = append(ready, commits[i])
		}
	}

	// Sort ready list by date (newest first)
	sort.Slice(ready, func(i, j int) bool {
		return ready[i].Date.After(ready[j].Date)
	})

	// Process commits in topological order
	var result []domain.Commit
	seen := make(map[string]bool)

	for len(ready) > 0 {
		// Take the newest commit from ready list
		commit := ready[0]
		ready = ready[1:]

		if seen[commit.Hash] {
			continue
		}
		seen[commit.Hash] = true
		result = append(result, commit)

		// Decrement child count for parents
		for _, parentHash := range commit.Parents {
			var parentCommit *domain.Commit
			if c, exists := hashToCommit[parentHash]; exists {
				parentCommit = c
			} else if len(parentHash) >= 7 {
				if c, exists := hashToCommit[parentHash[:7]]; exists {
					parentCommit = c
				}
			}

			if parentCommit != nil && !seen[parentCommit.Hash] {
				childCount[parentCommit.Hash]--
				if childCount[parentCommit.Hash] == 0 {
					// Insert into ready list maintaining date order
					inserted := false
					for i := range ready {
						if parentCommit.Date.After(ready[i].Date) {
							ready = append(ready[:i], append([]domain.Commit{*parentCommit}, ready[i:]...)...)
							inserted = true
							break
						}
					}
					if !inserted {
						ready = append(ready, *parentCommit)
					}
				}
			}
		}
	}

	return result
}

func (r *Reader) LoadBranches(path string) ([]domain.Branch, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	return r.loadBranchesFromRepo(repo)
}

func (r *Reader) loadBranchesFromRepo(repo *git.Repository) ([]domain.Branch, error) {
	var branches []domain.Branch

	// Local branches
	branchIter, err := repo.Branches()
	if err != nil {
		return nil, err
	}

	err = branchIter.ForEach(func(ref *plumbing.Reference) error {
		branches = append(branches, domain.Branch{
			Name:     ref.Name().Short(),
			IsRemote: false,
			HeadHash: ref.Hash().String(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Remote branches
	refs, err := repo.References()
	if err != nil {
		return nil, err
	}

	err = refs.ForEach(func(ref *plumbing.Reference) error {
		if strings.HasPrefix(ref.Name().String(), "refs/remotes/") {
			branches = append(branches, domain.Branch{
				Name:     ref.Name().Short(),
				IsRemote: true,
				HeadHash: ref.Hash().String(),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return branches, nil
}

func firstLine(s string) string {
	if before, _, ok := strings.Cut(s, "\n"); ok {
		return before
	}
	return s
}

// loadTagRefs returns a map of commit hash to tag names.
// Handles both lightweight tags (point directly to commit) and
// annotated tags (point to tag object that references commit).
func loadTagRefs(repo *git.Repository) map[string][]string {
	tagRefs := make(map[string][]string)

	tags, err := repo.Tags()
	if err != nil {
		return tagRefs
	}

	tags.ForEach(func(ref *plumbing.Reference) error {
		tagName := ref.Name().Short()
		hash := ref.Hash()

		// Try to resolve as annotated tag first
		tagObj, err := repo.TagObject(hash)
		if err == nil {
			// Annotated tag - get the commit it points to
			commitHash, err := tagObj.Commit()
			if err == nil {
				tagRefs[commitHash.Hash.String()] = append(tagRefs[commitHash.Hash.String()], tagName)
			}
		} else {
			// Lightweight tag - hash is the commit directly
			tagRefs[hash.String()] = append(tagRefs[hash.String()], tagName)
		}
		return nil
	})

	return tagRefs
}

// getCommitChanges returns changes between commit and its first parent.
// For initial commits, compares against empty tree.
func getCommitChanges(repo *git.Repository, commitHash string) (object.Changes, error) {
	hash := plumbing.NewHash(commitHash)
	commit, err := repo.CommitObject(hash)
	if err != nil {
		return nil, err
	}

	commitTree, err := commit.Tree()
	if err != nil {
		return nil, err
	}

	if commit.NumParents() == 0 {
		return object.DiffTree(nil, commitTree)
	}

	parent, err := commit.Parent(0)
	if err != nil {
		return nil, err
	}

	parentTree, err := parent.Tree()
	if err != nil {
		return nil, err
	}

	return object.DiffTree(parentTree, commitTree)
}

// LoadFileDiff returns the diff for a specific file in a commit
func (r *Reader) LoadFileDiff(path string, commitHash string, filePath string) (string, bool, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return "", false, err
	}

	changes, err := getCommitChanges(repo, commitHash)
	if err != nil {
		return "", false, err
	}

	// Find the change for the requested file
	for _, change := range changes {
		var changePath string
		if change.To.Name != "" {
			changePath = change.To.Name
		} else {
			changePath = change.From.Name
		}

		if changePath == filePath {
			patch, err := change.Patch()
			if err != nil {
				return "", false, err
			}
			if patch == nil {
				return "", true, nil // Binary file
			}
			patchStr := patch.String()
			// Check if it's a binary diff
			if strings.Contains(patchStr, "Binary files") {
				return "", true, nil
			}
			return patchStr, false, nil
		}
	}

	return "", false, nil // File not found
}

func (r *Reader) LoadFileChanges(path string, commitHash string) ([]domain.FileChange, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	return fileChanges(repo, commitHash)
}

// LoadFileChangesFor returns the file changes of each commit in hashes, keyed
// by hash; a commit that fails to load is left out. It opens the repository
// once for the whole batch, because every open rebuilds go-git's pack index
// (~55 MB for a 44k-commit repo). Nothing is kept after it returns.
func (r *Reader) LoadFileChangesFor(path string, hashes []string) (map[string][]domain.FileChange, error) {
	repo, err := git.PlainOpen(path)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]domain.FileChange, len(hashes))
	for _, hash := range hashes {
		if files, err := fileChanges(repo, hash); err == nil && files != nil {
			result[hash] = files
		}
	}
	return result, nil
}

func fileChanges(repo *git.Repository, commitHash string) ([]domain.FileChange, error) {
	changes, err := getCommitChanges(repo, commitHash)
	if err != nil {
		return nil, err
	}

	var result []domain.FileChange
	for _, change := range changes {
		fc := domain.FileChange{}

		// Determine status and path
		action, err := change.Action()
		if err != nil {
			continue
		}

		switch action {
		case merkletrie.Insert:
			fc.Status = domain.FileAdded
			fc.Path = change.To.Name
		case merkletrie.Delete:
			fc.Status = domain.FileDeleted
			fc.Path = change.From.Name
		case merkletrie.Modify:
			fc.Status = domain.FileModified
			fc.Path = change.To.Name
			// Check for rename
			if change.From.Name != change.To.Name {
				fc.Status = domain.FileRenamed
				fc.OldPath = change.From.Name
			}
		}

		// Get line stats
		patch, err := change.Patch()
		if err == nil && patch != nil {
			for _, fileStat := range patch.Stats() {
				fc.Additions += fileStat.Addition
				fc.Deletions += fileStat.Deletion
			}
		}

		result = append(result, fc)
	}

	return result, nil
}
