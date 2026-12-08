package domain

import "time"

type Commit struct {
	Hash        string
	ShortHash   string // first 7 chars
	Author      string
	Email       string
	Date        time.Time
	Message     string // first line only
	FullMessage string
	Parents     []string // parent hashes
	BranchRefs  []string // branches pointing here
	Tags        []string // tags pointing here
}

type Branch struct {
	Name     string
	IsRemote bool
	HeadHash string
	Color    string // assigned during rendering
}

type Repository struct {
	Path     string
	Commits  []Commit
	Branches []Branch
	HEAD     string // current HEAD hash or branch name
}

type FileStatus int

const (
	FileAdded FileStatus = iota
	FileModified
	FileDeleted
	FileRenamed
	FileCopied
)

type FileChange struct {
	Path      string // cleaned for display
	RawPath   string // as stored in git: the key for LoadFileDiff, never shown
	Status    FileStatus
	OldPath   string // for renames
	Additions int
	Deletions int
}

// TreeSummary describes the files at HEAD: what a repository is made of.
type TreeSummary struct {
	Files      int
	Languages  []Count // by file extension, most files first; vendored code left out
	Dirs       []Count // top-level directories by file count, most first
	Readme     string  // path of the top-level README, empty if none
	CodeOwners string  // path of the CODEOWNERS file, empty if none
}

// Count is a name with how often it occurs.
type Count struct {
	Name string
	N    int
}
