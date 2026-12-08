package tui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/nogo/gitree/internal/git"
)

// Payloads a hostile repository can carry: clear the screen, write the
// clipboard, plant a link, reverse the text that follows.
const (
	clearScreen = "\x1b[2J"
	clipboard   = "\x1b]52;c;ZWNobw==\x07"
	link        = "\x1b]8;;evil\x1b\\"
	reverse     = "\u202E"
	payload     = clearScreen + clipboard + link + reverse
	// pathPayload is what go-git still diffs in a path: C1 CSI and bidi.
	pathPayload = "\u009B2J" + reverse
)

// sgr is the only escape sequence lipgloss emits: Select Graphic Rendition.
var sgr = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// TestHostileRepository renders a repository whose subject, body, author,
// email, file names, diff, branch and tag all carry terminal control
// sequences, and checks every view: once lipgloss's own colour codes are
// removed, no control character, C1 code or bidi control may remain, and the
// hostile text must still show (as U+FFFD), so the view really rendered it.
func TestHostileRepository(t *testing.T) {
	dir := hostileRepo(t)
	r := git.NewReader()
	repo, err := r.LoadRepository(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := func() Model {
		return send(NewModel(repo, dir, nil, r), tea.WindowSizeMsg{Width: 140, Height: 40})
	}

	views := map[string]Model{}
	views["graph"] = fresh()

	m := send(fresh(), key("enter"))
	m = send(m, m.loadExpandedFiles()())
	views["expanded commit"] = m
	m = send(m, key("enter"))
	m = send(m, m.loadFileDiff()())
	views["diff"] = m

	views["author suggestions"] = openQuery(fresh(), "@")
	views["branch suggestions"] = openQuery(fresh(), "#")
	views["tag suggestions"] = openQuery(fresh(), "tag:")
	views["result panel"] = send(openQuery(fresh(), "subject"), key("enter"))

	m = send(fresh(), key("i"))
	m = send(m, m.loadRepoInsights()(), m.loadInsights(m.insightsSeq)())
	for i, page := range []string{"overview", "activity", "people", "branches"} {
		views["insights "+page] = send(m, key(string(rune('1'+i))))
	}

	// Paths are cleaned for display; the diff lookup must still find each
	// file, and the twins must not open each other's diff.
	head := repo.Commits[0].Hash
	changes, err := r.LoadFileChanges(dir, head)
	if err != nil || len(changes) != 4 {
		t.Fatalf("file changes = %d, %v; want 4", len(changes), err)
	}
	twins := map[string]string{"c\u009B": "first twin", "c\u202E": "second twin"}
	for _, fc := range changes {
		diff, _, err := r.LoadFileDiff(dir, head, fc.RawPath)
		if err != nil || diff == "" {
			t.Errorf("no diff for %q: %v", fc.RawPath, err)
		}
		if want, ok := twins[fc.RawPath]; ok && !strings.Contains(diff, want) {
			t.Errorf("diff for %q lacks %q:\n%s", fc.RawPath, want, diff)
		}
	}

	for name, m := range views {
		t.Run(name, func(t *testing.T) {
			screen := sgr.ReplaceAllString(m.View().Content, "")
			for i, r := range screen {
				if r != '\n' && (r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f ||
					r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069) {
					t.Fatalf("control %U at byte %d: %q", r, i, screen[max(0, i-20):min(len(screen), i+20)])
				}
			}
			if !strings.ContainsRune(screen, 0xFFFD) {
				t.Errorf("hostile text not on screen; the view didn't render it:\n%s", screen)
			}
		})
	}
}

// openQuery opens the query line and types s rune by rune, leaving it open.
func openQuery(m Model, s string) Model {
	m = send(m, key("/"))
	for _, r := range s {
		m = send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

// hostileRepo builds a repository with payload in every field gitree shows.
// It writes objects and refs directly, as an attacker's own tools would:
// go-git refuses such paths and ref names when it writes them, not when it
// reads them.
func hostileRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	s := repo.Storer
	store := func(o interface {
		Encode(plumbing.EncodedObject) error
	}) plumbing.Hash {
		obj := s.NewEncodedObject()
		if err := o.Encode(obj); err != nil {
			t.Fatal(err)
		}
		h, err := s.SetEncodedObject(obj)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	blob := func(content string) plumbing.Hash {
		obj := s.NewEncodedObject()
		obj.SetType(plumbing.BlobObject)
		w, _ := obj.Writer()
		_, _ = w.Write([]byte(content))
		_ = w.Close()
		h, err := s.SetEncodedObject(obj)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	file := func(name, content string) object.TreeEntry {
		return object.TreeEntry{Name: name, Mode: filemode.Regular, Hash: blob(content)}
	}
	sig := object.Signature{
		Name:  "Mallory" + payload,
		Email: "mallory" + payload + "@example.com",
		When:  time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}
	// The parent adds a file name with C0 controls; the Overview lists it.
	// (go-git refuses to diff a commit whose directory names hold C0
	// controls, so the file list shows its error state for those.)
	older := []object.TreeEntry{
		file("README"+payload+".md", "# readme\n"),
	}
	parent := store(&object.Commit{
		Author: sig, Committer: sig, Message: "add readme\n",
		TreeHash: store(&object.Tree{Entries: older}),
	})
	// The newest commit adds a directory and a file with C1 and bidi
	// controls, which go-git diffs: the file list and the diff show them. The
	// twins clean to the same display path "c\uFFFD" but differ in content.
	// Entries are in git order: byte-wise by name.
	nested := store(&object.Tree{Entries: []object.TreeEntry{file("f.go", "package f\n")}})
	commit := store(&object.Commit{
		Author: sig, Committer: sig, ParentHashes: []plumbing.Hash{parent},
		Message: "area" + clearScreen + reverse + ": subject " + payload + "\n\nbody " + payload + "\n",
		TreeHash: store(&object.Tree{Entries: append(older,
			file("c\u009B", "first twin\n"),
			file("c\u202E", "second twin\n"),
			object.TreeEntry{Name: "e" + pathPayload, Mode: filemode.Dir, Hash: nested},
			file("x.g"+pathPayload, "body "+payload+"\n"),
		)}),
	})
	refs := commit.String() + " refs/heads/main\n" +
		commit.String() + " refs/heads/evil" + payload + "\n" +
		commit.String() + " refs/tags/v1" + payload + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".git", "packed-refs"), []byte(refs), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
