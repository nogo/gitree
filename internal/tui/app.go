package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/diff"
	"github.com/nogo/gitree/internal/tui/filtering"
	"github.com/nogo/gitree/internal/tui/histogram"
	"github.com/nogo/gitree/internal/tui/insights"
	"github.com/nogo/gitree/internal/tui/list"
	"github.com/nogo/gitree/internal/tui/query"
	"github.com/nogo/gitree/internal/tui/search"
	"github.com/nogo/gitree/internal/watcher"
)

// Spinner frames for loading animation
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// liveDelay is the pause in typing after which the query line filters.
const liveDelay = 150 * time.Millisecond

// spinnerTick returns a command that sends a tick after a delay
func spinnerTick() tea.Cmd {
	return tea.Tick(80*time.Millisecond, func(t time.Time) tea.Msg {
		return SpinnerTickMsg{}
	})
}

// overlay is the panel drawn over the whole screen. While one is open it
// gets every key, and other messages are dropped.
type overlay int

const (
	noOverlay overlay = iota
	helpOverlay
	highlightOverlay
)

type Model struct {
	repo            *domain.Repository
	repoPath        string
	reader          domain.GitReader
	list            list.Model
	diffView        diff.DiffView
	filters         *filtering.Manager
	search          search.Search
	bar             query.Bar
	histogram       histogram.Histogram
	insights        insights.InsightsView
	watcher         *watcher.Watcher
	watching        bool
	showDiff        bool
	overlay         overlay
	showInsights    bool
	insightsLoading bool
	insightsSeq     int // the insights load whose result is wanted
	// The repository the repository-wide insights were last requested for;
	// they change only on a reload, not with the query.
	repoInsightsFor *domain.Repository
	spinning        bool
	// Live filtering while the query line is open: each change bumps
	// liveSeq, and a tick or result carrying an older seq is dropped.
	liveSeq      int
	filtering    bool        // a live apply runs in the background
	liveChanged  bool        // a live result was shown since the line opened
	beforeBar    query.Query // the query when the line opened; Esc restores it
	spinnerFrame int
	width        int
	height       int
	ready        bool
	err          error
}

func NewModel(repo *domain.Repository, repoPath string, w *watcher.Watcher, reader domain.GitReader) Model {
	bar := query.NewBar()
	bar.SetSource(query.NewSource(repo))
	return Model{
		bar:       bar,
		repo:      repo,
		repoPath:  repoPath,
		reader:    reader,
		list:      list.New(repo),
		diffView:  diff.New(),
		filters:   filtering.New(repo),
		search:    search.New(),
		histogram: histogram.New(repo.Commits, 80), // default width, will resize
		insights:  insights.New(),
		watcher:   w,
		watching:  w != nil,
	}
}

func (m Model) Init() tea.Cmd {
	if m.watcher != nil {
		return m.watchForChanges()
	}
	return nil
}

// watchForChanges returns a command that waits for watcher signal
func (m Model) watchForChanges() tea.Cmd {
	return func() tea.Msg {
		<-m.watcher.Changes()
		return RepoChangedMsg{}
	}
}

// reloadRepo returns a command that reloads repository data
func (m Model) reloadRepo() tea.Cmd {
	reader := m.reader
	repoPath := m.repoPath
	return func() tea.Msg {
		repo, err := reader.LoadRepository(repoPath)
		return RepoLoadedMsg{Repo: repo, Err: err}
	}
}

// loadFileDiff returns a command that loads the diff for the current file
func (m Model) loadFileDiff() tea.Cmd {
	commit := m.list.SelectedCommit()
	if commit == nil {
		return nil
	}
	reader := m.reader
	filePath := m.diffView.CurrentRawPath()
	fileIndex := m.diffView.FileIndex()
	repoPath := m.repoPath
	commitHash := commit.Hash

	return func() tea.Msg {
		diff, isBinary, err := reader.LoadFileDiff(repoPath, commitHash, filePath)
		return DiffLoadedMsg{
			FilePath:  filePath,
			Diff:      diff,
			IsBinary:  isBinary,
			FileIndex: fileIndex,
			Err:       err,
		}
	}
}

// loadExpandedFiles returns a command that loads files for the expanded commit
func (m Model) loadExpandedFiles() tea.Cmd {
	commit := m.list.SelectedCommit()
	if commit == nil {
		return nil
	}
	reader := m.reader
	hash := commit.Hash
	path := m.repoPath
	return func() tea.Msg {
		files, err := reader.LoadFileChanges(path, hash)
		return ExpandedFilesLoadedMsg{Files: files, Err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// A modal state takes all user input. Other messages (repo changes,
	// loads, resizes) fall through: dropping RepoChangedMsg would stop the
	// watcher for the rest of the session.
	modal := m.overlay != noOverlay || m.bar.IsOpen() || m.histogram.IsFocused()
	if _, isMouse := msg.(tea.MouseMsg); isMouse && modal {
		return m, nil
	}

	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case keyMsg.String() == "ctrl+c":
			return m, tea.Quit
		case m.overlay != noOverlay:
			return m.updateOverlay(keyMsg)
		case m.bar.IsOpen():
			return m.updateBar(keyMsg)
		case m.histogram.IsFocused():
			return m.updateHistogram(keyMsg)
		}
	}

	switch msg := msg.(type) {
	case RepoChangedMsg:
		// Repo changed, trigger reload and re-arm watcher
		return m, tea.Batch(
			m.reloadRepo(),
			m.watchForChanges(),
		)

	case RepoLoadedMsg:
		if msg.Err == nil {
			m.repo = msg.Repo
			// A live result still running is for the old history: drop it.
			m.liveSeq++
			m.filtering = false
			m.filters.UpdateRepo(msg.Repo)
			m.bar.SetSource(query.NewSource(msg.Repo))
			m.histogram.Recalculate(msg.Repo.Commits, m.width)
			m.syncHistogramRange()
			cmd := m.applyAllFilters()
			// Reapply highlight if active
			if m.filters.AuthorHighlightActive() {
				m.applyHighlight()
			}
			return m, cmd
		}
		return m, nil

	case ExpandedFilesLoadedMsg:
		if msg.Err == nil {
			m.list.SetExpandedFiles(msg.Files)
		} else {
			m.list.SetExpandedFilesError()
		}
		return m, nil

	case DiffLoadedMsg:
		if msg.Err == nil {
			m.diffView.SetDiff(msg.Diff, msg.IsBinary)
		} else {
			m.diffView.SetDiff("", false)
		}
		return m, nil

	case InsightsLoadedMsg:
		if msg.Seq != m.insightsSeq {
			return m, nil // a newer load is on its way
		}
		m.insightsLoading = false
		m.insights.SetSize(m.width, m.insightsContentHeight())
		m.insights.Recalculate(msg.Commits, msg.FileChanges)
		return m, nil

	case RepoInsightsLoadedMsg:
		if msg.Repo == m.repo {
			m.insights.SetRepoData(msg.Data)
		}
		return m, nil

	case SpinnerTickMsg:
		if m.insightsLoading || m.filtering {
			m.spinnerFrame = (m.spinnerFrame + 1) % len(spinnerFrames)
			return m, spinnerTick()
		}
		m.spinning = false
		return m, nil

	case liveTickMsg:
		return m.startLiveFilter(msg.seq)

	case liveResultMsg:
		if msg.seq != m.liveSeq {
			return m, nil // the line changed since; a newer result follows
		}
		m.filtering = false
		m.liveChanged = true
		m.filters.SetQuery(msg.q)
		m.search.SetTerms(msg.q.Text)
		m.syncHistogramRange()
		return m, m.install(msg.result, msg.matches)

	case tea.KeyPressMsg:
		// Handle diff view keys
		if m.showDiff {
			switch msg.String() {
			case "q", "esc":
				m.diffView.Hide()
				m.showDiff = false
				return m, nil
			case "h", "left":
				// Previous file
				if m.diffView.PrevFile() {
					return m, m.loadFileDiff()
				}
				return m, nil
			case "l", "right":
				// Next file
				if m.diffView.NextFile() {
					return m, m.loadFileDiff()
				}
				return m, nil
			}
			m.diffView, _ = m.diffView.Update(msg)
			return m, nil
		}

		// Handle expanded commit view keys
		if m.list.IsExpanded() {
			switch msg.String() {
			case "esc":
				m.list.Collapse()
				return m, nil
			case "enter":
				// Open diff for selected file
				if m.list.HasExpandedFiles() {
					m.diffView.Show(m.list.ExpandedFiles(), m.list.FileCursor())
					m.diffView.SetSize(m.width, m.height)
					m.showDiff = true
					return m, m.loadFileDiff()
				}
				return m, nil
			case "j", "down":
				// Navigate within file list
				m.list.FileCursorDown()
				return m, nil
			case "k", "up":
				// Navigate within file list
				m.list.FileCursorUp()
				return m, nil
			case "q":
				// q closes the current view; it quits only from the graph.
				m.list.Collapse()
				return m, nil
			}
			// Block all other keys (including commit navigation) when expanded
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "enter":
			selected := m.list.SelectedCommit()
			if selected != nil {
				m.list.Expand()
				return m, m.loadExpandedFiles()
			}
			return m, nil

		case "a":
			m.openBar("author:")
			return m, nil

		case "b":
			m.openBar("branch:")
			return m, nil

		case "t":
			m.openBar("tag:")
			return m, nil

		case "A":
			m.filters.AuthorHighlight().SetSize(m.width, m.height)
			m.overlay = highlightOverlay
			return m, nil

		case "?":
			m.overlay = helpOverlay
			return m, nil

		case "/":
			m.openBar("")
			return m, nil

		case "n":
			// Next search match
			if m.search.MatchCount() > 0 {
				m.search.NextMatch()
				m.jumpToCurrentMatch()
			}
			return m, nil

		case "N":
			// Previous search match
			if m.search.MatchCount() > 0 {
				m.search.PrevMatch()
				m.jumpToCurrentMatch()
			}
			return m, nil

		case "r":
			// Show or hide the timeline
			m.histogram.Toggle()
			m.recalculateListHeight()
			m.insights.SetSize(m.width, m.insightsContentHeight())
			return m, nil

		case "i":
			// Toggle insights view
			m.showInsights = !m.showInsights
			if m.showInsights {
				return m, m.reloadInsights()
			}
			return m, nil

		case "1", "2", "3", "4":
			if m.showInsights {
				m.insights.SetPage(insights.Page(msg.String()[0] - '1'))
			}
			return m, nil

		case "tab":
			// Switch focus to histogram (if visible)
			if m.histogram.IsVisible() {
				m.histogram.SetFocused(true)
			}
			return m, nil

		case "c":
			// Clear all filters, highlight, and search
			m.filters.Reset()
			m.list.SetHighlightedEmails(nil)
			return m, m.applyQuery(query.Query{})

		case "esc":
			// Esc closes the search; the filters stay.
			if m.search.IsActive() {
				q := m.currentQuery()
				q.Text = nil
				return m, m.applyQuery(q)
			}
			return m, nil
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		// Recalculate histogram with new width
		m.histogram.Recalculate(m.repo.Commits, msg.Width)
		m.syncHistogramRange()
		m.recalculateListHeight()
		m.diffView.SetSize(msg.Width, msg.Height)
		m.filters.AuthorHighlight().SetSize(msg.Width, msg.Height)
		m.insights.SetSize(msg.Width, m.insightsContentHeight())
	}

	// Route updates to list
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// updateOverlay routes a key to the open overlay. On Enter the highlight
// overlay applies its author; Esc closes without applying.
func (m Model) updateOverlay(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var done, cancelled bool
	switch m.overlay {
	case helpOverlay:
		switch k.String() {
		case "esc", "?", "q", "enter":
			done = true
		}
	case highlightOverlay:
		ah := m.filters.AuthorHighlight()
		*ah, _, done, cancelled = ah.Update(k)
	}
	if !done && !cancelled {
		return m, nil
	}
	closed := m.overlay
	m.overlay = noOverlay
	if !cancelled && closed == highlightOverlay {
		m.applyHighlight()
	}
	return m, nil
}

// openBar opens the query line with the active query and extra appended.
func (m *Model) openBar(extra string) {
	m.beforeBar = m.currentQuery()
	m.liveChanged = false
	m.bar.Open(m.beforeBar.String(), extra)
}

// updateBar routes a key to the open query line. A change filters live after
// liveDelay without typing; Enter applies the line at once; Esc restores the
// query from before the line opened.
func (m Model) updateBar(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	bar, ev, cmd := m.bar.Update(k)
	m.bar = bar
	switch {
	case ev.Applied != nil:
		m.liveSeq++
		m.filtering = false
		return m, tea.Batch(cmd, m.applyQuery(*ev.Applied))
	case ev.Cancelled:
		m.liveSeq++
		m.filtering = false
		if m.liveChanged {
			return m, m.applyQuery(m.beforeBar)
		}
	case ev.Changed:
		m.liveSeq++
		seq := m.liveSeq
		return m, tea.Batch(cmd, tea.Tick(liveDelay, func(time.Time) tea.Msg { return liveTickMsg{seq} }))
	}
	return m, cmd
}

// startLiveFilter applies the query line in a background command, if the
// line is still open, unchanged since seq, and readable.
func (m Model) startLiveFilter(seq int) (tea.Model, tea.Cmd) {
	if seq != m.liveSeq || !m.bar.IsOpen() {
		return m, nil
	}
	q, ok := m.bar.Query()
	if !ok {
		return m, nil // e.g. a half-typed date; the last result stays
	}
	m.filtering = true
	snap := m.filters.Snapshot()
	apply := func() tea.Msg {
		result := snap.Apply(q)
		return liveResultMsg{seq: seq, q: q, result: result, matches: search.Find(result.Commits, q.Text)}
	}
	return m, tea.Batch(apply, m.spin())
}

// spin starts the spinner unless it already turns.
func (m *Model) spin() tea.Cmd {
	if m.spinning {
		return nil
	}
	m.spinning = true
	return spinnerTick()
}

// updateHistogram handles keys while the timeline has focus. Enter, Tab,
// Esc and q go back to the graph and keep the range; x clears it.
func (m Model) updateHistogram(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "tab", "enter", "esc", "q":
		m.histogram.SetFocused(false)
		return m, nil
	}
	var changed bool
	m.histogram, _, changed = m.histogram.Update(k)
	if changed {
		return m, m.applyHistogramRange()
	}
	return m, nil
}

// currentQuery is the whole query line: the filters plus the search text.
func (m Model) currentQuery() query.Query {
	q := m.filters.Query()
	q.Text = m.search.Terms()
	return q
}

// applyQuery makes q the active query: its qualifiers filter, its free text
// searches, and its date shows as the timeline's range.
func (m *Model) applyQuery(q query.Query) tea.Cmd {
	m.filters.SetQuery(q)
	m.search.SetTerms(q.Text)
	m.syncHistogramRange()
	return m.applyAllFilters()
}

// syncHistogramRange shows the query's date as the timeline's selection.
func (m *Model) syncHistogramRange() {
	if d := m.filters.Query().Date; d != nil {
		m.histogram.SelectTime(d.Start, d.End)
	} else {
		m.histogram.Reset()
	}
}

// applyHistogramRange writes the range picked in the timeline into the
// query as whole days, so the query line reads it back as typed text.
func (m *Model) applyHistogramRange() tea.Cmd {
	q := m.filters.Query()
	q.Date = nil
	if start, end, ok := m.histogram.SelectedRange(); ok {
		raw := query.FormatDay(start) + ".." + query.FormatDay(end.Add(-time.Nanosecond))
		if d, err := query.ParseDate(raw, time.Now()); err == nil {
			q.Date = &d
		}
	}
	m.filters.SetQuery(q)
	return m.applyAllFilters()
}

func (m *Model) applyHighlight() {
	emails := m.filters.HighlightedEmails()
	m.list.SetHighlightedEmails(emails)
}

func (m *Model) recalculateListHeight() {
	// Header(1) + separator(1) + column headers(1) + separator(1) + footer(1) = 5 lines
	// Plus the search results and the histogram if visible
	histHeight := m.histogram.Height()
	contentHeight := max(m.height-5-histHeight-m.resultsHeight(), 1)
	m.list.SetSize(m.width, contentHeight)
}

func (m *Model) insightsContentHeight() int {
	// Header(1) + separator(1) + separator(1) + footer(1) = 4 lines (no column headers)
	// Plus histogram height if visible
	histHeight := m.histogram.Height()
	contentHeight := max(m.height-4-histHeight, 1)
	return contentHeight
}

// applyAllFilters applies the active query now, on the UI thread.
func (m *Model) applyAllFilters() tea.Cmd {
	result := m.filters.ApplyFilters()
	// The search runs on what the filters left
	return m.install(result, search.Find(result.Commits, m.search.Terms()))
}

// install shows a filter result and its search matches: the list, the marks
// in the list and the timeline, the result panel, and insights if open.
func (m *Model) install(result filtering.Result, matches []int) tea.Cmd {
	if result.IsFiltered {
		m.list.SetFilteredCommits(result.Commits, m.repo)
	} else {
		m.list.SetRepo(m.repo)
	}
	m.search.SetMatches(matches)
	if !m.search.IsActive() {
		m.list.SetMatchIndices(nil)
		m.histogram.SetMatches(nil)
	} else {
		m.list.SetMatchIndices(matches)
		dates := make([]time.Time, len(matches))
		for i, idx := range matches {
			dates[i] = result.Commits[idx].Date
		}
		m.histogram.SetMatches(dates)
	}
	m.recalculateListHeight()
	m.jumpToCurrentMatch()

	if m.showInsights {
		return m.reloadInsights()
	}
	return nil
}

// reloadInsights loads insights for the commits in view. Only the newest
// load's result is shown, so fast live filtering can't show an older one.
func (m *Model) reloadInsights() tea.Cmd {
	m.insightsSeq++
	m.insightsLoading = true
	cmds := []tea.Cmd{m.loadInsights(m.insightsSeq), m.spin()}
	if m.repoInsightsFor != m.repo {
		m.repoInsightsFor = m.repo
		cmds = append(cmds, m.loadRepoInsights())
	}
	return tea.Batch(cmds...)
}

// loadRepoInsights computes the repository-wide insights: the overview with
// the files at HEAD, branch health and releases.
func (m Model) loadRepoInsights() tea.Cmd {
	repo, reader, repoPath := m.repo, m.reader, m.repoPath
	return func() tea.Msg {
		tree, err := reader.LoadTreeSummary(repoPath)
		return RepoInsightsLoadedMsg{Repo: repo, Data: insights.ComputeRepoData(repo, tree, err, time.Now())}
	}
}

// loadInsights returns a command that loads insights data asynchronously
func (m Model) loadInsights(seq int) tea.Cmd {
	// Capture values for the closure
	commits := m.list.Commits()
	reader := m.reader
	repoPath := m.repoPath

	return func() tea.Msg {
		// Convert to pointer slice for insights
		commitPtrs := make([]*domain.Commit, len(commits))
		for i := range commits {
			commitPtrs[i] = &commits[i]
		}

		// Limit file change loading for performance on large repos
		// Author stats use all commits (fast - just metadata)
		// File stats only need recent commits to be meaningful
		const maxFileChangeCommits = 200
		fileChangeLimit := min(len(commits), maxFileChangeCommits)

		hashes := make([]string, fileChangeLimit)
		for i := range hashes {
			hashes[i] = commits[i].Hash
		}
		fileChanges, err := reader.LoadFileChangesFor(repoPath, hashes)
		if err != nil {
			fileChanges = nil // insights shows author stats without file stats
		}

		return InsightsLoadedMsg{
			Seq:         seq,
			Commits:     commitPtrs,
			FileChanges: fileChanges,
		}
	}
}

// View is the program screen: the alt screen with cell-motion mouse reports
// around [Model.render].
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// render draws the current screen as a styled string.
func (m Model) render() string {
	if !m.ready {
		return "Loading..."
	}
	switch m.overlay {
	case helpOverlay:
		return m.renderHelp()
	case highlightOverlay:
		return m.filters.AuthorHighlight().View()
	}
	if m.showInsights {
		return m.renderInsightsLayout()
	}
	if m.showDiff {
		return m.renderWithDiff()
	}
	return m.renderLayout()
}

// renderWithDiff shows the diff view as a centered overlay
func (m Model) renderWithDiff() string {
	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		m.diffView.View(),
	)
}

// Watching returns whether the watcher is active
func (m Model) Watching() bool {
	return m.watching
}

// FilteredCommitCount returns the number of commits currently displayed
func (m Model) FilteredCommitCount() int {
	return m.list.CommitCount()
}

// TotalCommitCount returns the total number of commits in the repo
func (m Model) TotalCommitCount() int {
	return len(m.repo.Commits)
}

// AuthorHighlightActive returns whether an author is currently highlighted
func (m Model) AuthorHighlightActive() bool {
	return m.filters.AuthorHighlightActive()
}

// HighlightedAuthorName returns the name of the highlighted author
func (m Model) HighlightedAuthorName() string {
	return m.filters.HighlightedAuthorName()
}

// jumpToCurrentMatch moves cursor to the current search match
func (m *Model) jumpToCurrentMatch() {
	idx := m.search.CurrentMatchCommitIndex()
	if idx >= 0 {
		m.list.SetCursor(idx)
	}
}

// HistogramVisible returns whether histogram is visible
func (m Model) HistogramVisible() bool {
	return m.histogram.IsVisible()
}

// HistogramFocused returns whether histogram is focused
func (m Model) HistogramFocused() bool {
	return m.histogram.IsFocused()
}

// HistogramView returns the histogram rendered view
func (m Model) HistogramView() string {
	return m.histogram.View()
}

// HistogramHeight returns the histogram height
func (m Model) HistogramHeight() int {
	return m.histogram.Height()
}

// SpinnerFrame returns the current spinner animation frame
func (m Model) SpinnerFrame() string {
	return spinnerFrames[m.spinnerFrame]
}

// InsightsLoading returns whether insights are currently loading
func (m Model) InsightsLoading() bool {
	return m.insightsLoading
}

// ApplyInitialFilters applies filters from CLI arguments as a query line.
func (m *Model) ApplyInitialFilters(branch, author, tag string) {
	var parts []string
	for _, p := range []struct{ name, value string }{{"branch", branch}, {"author", author}, {"tag", tag}} {
		if p.value != "" {
			parts = append(parts, p.name+`:"`+p.value+`"`)
		}
	}
	if q, err := query.Parse(strings.Join(parts, " "), time.Now()); err == nil && q.IsFiltered() {
		m.applyQuery(q)
	}
}

// renderHelp renders the help overlay
func (m Model) renderHelp() string {
	// Two columns so the whole list fits an 80x24 terminal.
	left := `Navigation
  j/k ↑/↓     Move cursor
  Ctrl+d/u    Page down/up
  g/G         First/last commit
  Enter       Open: commit, file diff
  Esc, q      Close the current view
  i           Insights view
  1-4         Insights page
  ?           This help
  q           Quit (from the graph)

Query line
  /           Edit the query
  a/b/t       Add author/branch/tag
  Tab ↑/↓     Take / pick suggestion
  Ctrl+w      Delete last word
  Ctrl+u      Clear the line
  n/N         Next/prev match
  Esc         Close the search
  A           Highlight author
  c           Clear everything`

	right := `Query examples
  author:ali  @ali     Author name or email
  branch:rel  #rel     Reachable from branch
  tag:v1.30   <v1.30   Reachable from tag
  date:6m     ~6m      Last 6 months (d w m y)
  date:2023-01..2023-06
  -@bot  -#rel         Hide what it matches
  #main -#release      On main, not on release
  flaky fix            Search text: jump, n/N
  Values match word parts. The same
  qualifier twice widens, different
  ones narrow.

Timeline
  r           Show/hide
  Tab         Focus
  h/l ←/→     Move cursor
  Space       Range start, then end
  x           Clear range
  +/- H/L     Zoom, pan
  Enter, Esc  Back to the graph

Commit and diff
  j/k         Next file / scroll
  h/l         Prev/next file`

	body := lipgloss.JoinVertical(lipgloss.Left,
		HelpTitleStyle.Render("Keyboard Shortcuts"),
		lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right),
		"",
		HelpHintStyle.Render("Esc, q or ? to close"),
	)

	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(0, 2)

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		style.Render(body),
	)
}
