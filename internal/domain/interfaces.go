package domain

type GitReader interface {
	LoadRepository(path string) (*Repository, error)
	LoadCommits(path string, limit int) ([]Commit, error)
	LoadBranches(path string) ([]Branch, error)
	LoadFileDiff(path, commitHash, filePath string) (string, bool, error)
	LoadFileChanges(path, commitHash string) ([]FileChange, error)
	LoadFileChangesFor(path string, commitHashes []string) (map[string][]FileChange, error)
	LoadTreeSummary(path string) (TreeSummary, error)
}

type RepositoryWatcher interface {
	Watch(path string) (<-chan struct{}, error)
	Stop()
}
