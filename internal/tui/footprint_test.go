package tui

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nogo/gitree/internal/git"
)

// TestFootprint drives a real repository through what a session does: load,
// render, open insights, and several watcher reloads. It prints live heap
// after each step, so growth per reload shows up as a rising line.
// Run it with `mise run measure:rss`; it skips without GITREE_FOOTPRINT_REPO.
// GITREE_FOOTPRINT_HEAP=<file> also writes a profile of the live heap at the end.
func TestFootprint(t *testing.T) {
	path := os.Getenv("GITREE_FOOTPRINT_REPO")
	if path == "" {
		t.Skip("set GITREE_FOOTPRINT_REPO to a repository path")
	}
	const reloads = 5

	reader := git.NewReader()
	repo, err := reader.LoadRepository(path)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("commits %d branches %d\n", len(repo.Commits), len(repo.Branches))
	reportHeap("read")

	m := NewModel(repo, path, nil, reader)
	m = send(m, tea.WindowSizeMsg{Width: 200, Height: 50})
	_ = m.View()
	reportHeap("loaded")

	start := time.Now()
	m = send(m, m.loadInsights()())
	fmt.Printf("time.insights %.2fs\n", time.Since(start).Seconds())
	m.showInsights = true
	_ = m.View()
	reportHeap("insights")

	for i := 1; i <= reloads; i++ {
		next, err := reader.LoadRepository(path)
		if err != nil {
			t.Fatal(err)
		}
		m = send(m, RepoLoadedMsg{Repo: next})
		_ = m.View()
		reportHeap(fmt.Sprintf("reload %d", i))
	}
	if out := os.Getenv("GITREE_FOOTPRINT_HEAP"); out != "" {
		writeHeapProfile(t, out)
	}
	runtime.KeepAlive(m)
}

// writeHeapProfile writes what is live now, while m is still referenced.
func writeHeapProfile(t *testing.T, path string) {
	runtime.GC()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := pprof.WriteHeapProfile(f); err != nil {
		t.Fatal(err)
	}
}

func reportHeap(step string) {
	runtime.GC()
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	fmt.Printf("heap.%s %.1f MiB (peak rss so far %.0f MiB)\n", step, float64(s.HeapInuse)/(1<<20), peakRSS())
}

// peakRSS returns the process's peak resident set size in MiB.
func peakRSS() float64 {
	var ru syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &ru) != nil {
		return 0
	}
	if runtime.GOOS == "darwin" {
		return float64(ru.Maxrss) / (1 << 20) // bytes
	}
	return float64(ru.Maxrss) / (1 << 10) // KiB
}
