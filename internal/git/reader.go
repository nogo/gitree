package git

import (
	"container/heap"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/utils/merkletrie"
	"github.com/nogo/gitree/internal/domain"
)

type Reader struct{}

// Object cache sizes. Walking history decodes each commit once, so a cache
// only costs memory there; diffing consecutive commits reuses trees.
const (
	walkCache = 8 * cache.MiByte
	diffCache = 32 * cache.MiByte
)

// openRepo opens the repository at path with pack files kept open across
// object reads. go-git's default reopens the pack for every object, which was
// ~70% of kubernetes' load time. done releases the descriptors.
func openRepo(path string, cacheSize cache.FileSize) (repo *git.Repository, done func(), err error) {
	plain, err := git.PlainOpen(path)
	if err != nil {
		return nil, nil, err
	}
	fsStorage, ok := plain.Storer.(*filesystem.Storage)
	if !ok {
		return plain, func() {}, nil
	}
	st := filesystem.NewStorageWithOptions(fsStorage.Filesystem(), cache.NewObjectLRU(cacheSize),
		filesystem.Options{KeepDescriptors: true})
	repo, err = git.Open(st, nil)
	if err != nil {
		return nil, nil, err
	}
	return repo, func() { st.Close() }, nil
}

func NewReader() *Reader {
	return &Reader{}
}

func (r *Reader) LoadRepository(path string) (*domain.Repository, error) {
	repo, done, err := openRepo(path, walkCache)
	if err != nil {
		return nil, err
	}
	defer done()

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
			head = line(headRef.Name().Short())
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
	repo, done, err := openRepo(path, walkCache)
	if err != nil {
		return nil, err
	}
	defer done()
	return r.loadCommitsFromRepo(repo, limit)
}

func (r *Reader) loadCommitsFromRepo(repo *git.Repository, limit int) ([]domain.Commit, error) {
	// Build map of branch refs pointing to each commit
	branchRefs := make(map[string][]string)
	branches, _ := repo.Branches()
	branches.ForEach(func(ref *plumbing.Reference) error {
		branchRefs[ref.Hash().String()] = append(branchRefs[ref.Hash().String()], line(ref.Name().Short()))
		return nil
	})

	// Also include remote branches
	refs, _ := repo.References()
	refs.ForEach(func(ref *plumbing.Reference) error {
		if strings.HasPrefix(ref.Name().String(), "refs/remotes/") {
			branchRefs[ref.Hash().String()] = append(branchRefs[ref.Hash().String()], line(ref.Name().Short()))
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
			Author:      line(c.Author.Name),
			Email:       line(c.Author.Email),
			Date:        c.Committer.When,
			Message:     line(firstLine(c.Message)),
			FullMessage: block(c.Message),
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
// with date as secondary sort key for commits at the same level: of the
// commits whose children are all placed, the newest goes next, and among equal
// dates the one that became ready first.
func topoSortCommits(commits []domain.Commit) []domain.Commit {
	if len(commits) == 0 {
		return commits
	}

	// Index by full hash and by 7-char prefix, for parents given as short hashes.
	index := make(map[string]int32, 2*len(commits))
	for i := range commits {
		index[commits[i].Hash] = int32(i)
		if len(commits[i].Hash) >= 7 {
			index[commits[i].Hash[:7]] = int32(i)
		}
	}
	find := func(hash string) (int32, bool) {
		if i, ok := index[hash]; ok {
			return i, true
		}
		if len(hash) >= 7 {
			i, ok := index[hash[:7]]
			return i, ok
		}
		return 0, false
	}

	// Count children per commit (in-degree for reverse topo order).
	children := make([]int32, len(commits))
	for i := range commits {
		for _, p := range commits[i].Parents {
			if j, ok := find(p); ok {
				children[j]++
			}
		}
	}

	ready := &readyQueue{commits: commits}
	for i := range commits {
		if children[i] == 0 {
			ready.items = append(ready.items, readyItem{index: int32(i)})
		}
	}
	// Commits with no children enter newest first; that order breaks date ties.
	slices.SortFunc(ready.items, func(a, b readyItem) int {
		return commits[b.index].Date.Compare(commits[a.index].Date)
	})
	for i := range ready.items {
		ready.items[i].seq = int32(i)
	}
	ready.next = int32(len(ready.items))
	heap.Init(ready)

	result := make([]domain.Commit, 0, len(commits))
	placed := make([]bool, len(commits))
	for ready.Len() > 0 {
		i := heap.Pop(ready).(readyItem).index
		if placed[i] {
			continue
		}
		placed[i] = true
		result = append(result, commits[i])

		for _, p := range commits[i].Parents {
			j, ok := find(p)
			if !ok || placed[j] {
				continue
			}
			children[j]--
			if children[j] == 0 {
				heap.Push(ready, readyItem{index: j, seq: ready.next})
				ready.next++
			}
		}
	}
	return result
}

// readyItem is a commit whose children are all placed. seq orders equal dates
// by when they became ready.
type readyItem struct {
	index int32
	seq   int32
}

// readyQueue is a heap of ready commits: newest first, then lowest seq.
type readyQueue struct {
	commits []domain.Commit
	items   []readyItem
	next    int32
}

func (q *readyQueue) Len() int { return len(q.items) }
func (q *readyQueue) Less(a, b int) bool {
	da, db := q.commits[q.items[a].index].Date, q.commits[q.items[b].index].Date
	if !da.Equal(db) {
		return da.After(db)
	}
	return q.items[a].seq < q.items[b].seq
}
func (q *readyQueue) Swap(a, b int) { q.items[a], q.items[b] = q.items[b], q.items[a] }
func (q *readyQueue) Push(x any)    { q.items = append(q.items, x.(readyItem)) }
func (q *readyQueue) Pop() any {
	last := q.items[len(q.items)-1]
	q.items = q.items[:len(q.items)-1]
	return last
}

func (r *Reader) LoadBranches(path string) ([]domain.Branch, error) {
	repo, done, err := openRepo(path, walkCache)
	if err != nil {
		return nil, err
	}
	defer done()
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
			Name:     line(ref.Name().Short()),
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
		// origin/HEAD is a symbolic ref to another remote branch, not a branch
		// of its own; listing it only adds a duplicate filter entry.
		if ref.Type() == plumbing.SymbolicReference {
			return nil
		}
		if strings.HasPrefix(ref.Name().String(), "refs/remotes/") {
			branches = append(branches, domain.Branch{
				Name:     line(ref.Name().Short()),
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
		tagName := line(ref.Name().Short())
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

// LoadFileDiff returns the diff for a specific file in a commit. filePath is
// the FileChange.RawPath; the diff comes back cleaned for display.
func (r *Reader) LoadFileDiff(path string, commitHash string, filePath string) (string, bool, error) {
	repo, done, err := openRepo(path, diffCache)
	if err != nil {
		return "", false, err
	}
	defer done()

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

		// filePath is FileChange.RawPath: two raw paths can clean to the
		// same display path, so only the raw one picks the right file.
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
			return block(patchStr), false, nil
		}
	}

	return "", false, nil // File not found
}

func (r *Reader) LoadFileChanges(path string, commitHash string) ([]domain.FileChange, error) {
	repo, done, err := openRepo(path, diffCache)
	if err != nil {
		return nil, err
	}
	defer done()
	return fileChanges(repo, commitHash)
}

// LoadFileChangesFor returns the file changes of each commit in hashes, keyed
// by hash; a commit that fails to load is left out. It opens the repository
// once for the whole batch, because every open rebuilds go-git's pack index
// (~55 MB for a 44k-commit repo). Nothing is kept after it returns.
func (r *Reader) LoadFileChangesFor(path string, hashes []string) (map[string][]domain.FileChange, error) {
	repo, done, err := openRepo(path, diffCache)
	if err != nil {
		return nil, err
	}
	defer done()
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
			fc.RawPath = change.To.Name
		case merkletrie.Delete:
			fc.Status = domain.FileDeleted
			fc.RawPath = change.From.Name
		case merkletrie.Modify:
			fc.Status = domain.FileModified
			fc.RawPath = change.To.Name
			// Check for rename
			if change.From.Name != change.To.Name {
				fc.Status = domain.FileRenamed
				fc.OldPath = line(change.From.Name)
			}
		}
		fc.Path = line(fc.RawPath)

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
