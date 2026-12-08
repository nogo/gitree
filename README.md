# gitree

Understand a git repository's history in the terminal — how branches relate, when things changed, who did them — without being able to break anything.

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)

## Why

You open an unfamiliar or busy repository and need to know *what happened, when, and by whom*. The usual options:

- `git log --graph --oneline --all` gives you a wall of text with no notion of time and no way to drill in.
- tig and lazygit are built to *act* on a repository: checkout, stage, rebase. Exploring with them means one wrong key away from changing something.

gitree is only for reading. It never writes to the repository, it treats time as an axis you can filter on, and it follows the repository live while you work in another terminal. Use it next to your git client, not instead of it.

## What it looks like

A small demo repository with three feature branches, a fix branch and three tags:

```
gitree                                                                                  shop-api
────────────────────────────────────────────────────────────────────────────────────────────────
  Graph  Message                                                     Author        Date     Hash
> ●      main Add refunds table                                         Bob      2w ago  474468d
  │ ●    feature/refunds Add refund endpoint                          Carol      3w ago  721c3a1
  ●─┘    Rotate signing keys                                           Dave       Nov 2  2d5b0a5
  ●─┐    <v0.3.0> Merge branch 'feature/web-checkout'                 Alice      Oct 14  7e86a05
  │ ●    feature/web-checkout Show order summary                       Erin      Oct 12  cac63af
  ● │    Add request logging                                          Alice       Oct 9  cdefd3c
  │ ●    Validate card form                                            Erin       Oct 6  afbe1b8
  ● │    Add migration runner                                           Bob       Oct 5  fbc553c
  │ ●    Add checkout page                                             Erin       Oct 2  633badb
  ●─┐    <v0.2.0> Merge branch 'feature/payments'                     Alice      Sep 25  3156148
  ●─│─┐  Merge branch 'fix/auth'                                      Alice      Sep 22  22278a1
  │ │ ●  fix/auth Fix token expiry check                               Dave      Sep 20  570a7ee
  │ ● │  feature/payments Retry failed payment webhooks               Carol      Sep 18  c437961
  ●─│─┘  Index orders by customer                                       Bob      Sep 16  3cb9727
  │ ●    Add payment provider client                                  Carol      Sep 15  88516a7
  ●─┘    <v0.1.0> Add orders schema                                     Bob       Sep 8  49bdfe7
  ●      Add HTTP server                                              Alice       Sep 3  97ec5a1
  ●      Initial project skeleton                                     Alice       Sep 1  3121ba0
────────────────────────────────────────────────────────────────────────────────────────────────
  Sep 01 '26       Sep 22 '26             Oct 13 '26             Nov 03 '26         Nov 24 '26
  ⣶      ⣀       ⣿      ⣶       ⣶      ⣶       ⣀              ⣀                      ⣀       ⣀
  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
● 18/18 commits      [/]query [tab]timeline [i]nsights [a]uthor [b]ranch [c]lear all [?]help [q]
```

Top to bottom: the commit graph with branch heads and `<tags>`, the date histogram of commit density, and the status bar (`●` means gitree is watching the repository for changes). More screens — commit, diff, query, timeline, every insights page — are in [docs/screens](docs/screens/README.md).

## How you use it

### What happened — the graph

Each lane is a branch; `┐` and `┘` show where branches fork and merge. The graph is only as wide as the lanes in view, so the messages keep their space. Press `Enter` on a commit to open its files inline, without losing your place in the graph:

```
> ● │    Add request logging                                          Alice       Oct 9  cdefd3c
  │ │   ╔════════════════════════════════════════════════════════════════════════════════════╗
  │ │   ║ Commit: cdefd3c4a83…                                                               ║
  │ │   ║ Author: Alice                                                                      ║
  │ │   ╟────────────────────────────────────────────────────────────────────────────────────╢
  │ │   ║ Files (1)  +1 -0                                                                   ║
  │ │   ║ > M api/server.go                                                            +1 -0 ║
  │ │   ╚══════════════════════ [j/k] file  [Enter] diff  [Esc] close ═══════════════════════╝
  │ ●    Validate card form                                            Erin       Oct 6  afbe1b8
```

`Enter` on a file opens its diff with syntax highlighting; `h` / `l` step through the commit's files.

### When — the timeline

The histogram shows when work happened. `Tab` focuses it, `Space` sets one end of a range and `Space` again the other, and the graph narrows to that window as you set it. The range goes into the query as `date:…`, and the footer shows its exact days. `x` clears it, `+` / `-` zoom, `H` / `L` pan, `Enter` goes back to the graph.

### By whom — the query line

`/` opens one line that holds every filter and the search:

```
/ author:carol branch:payments date:2026-09 retry
```

| Qualifier | Short | Filters to |
|---|---|---|
| `author:carol` | `@carol` | commits whose author name or email contains it |
| `branch:pay` | `#pay` | commits reachable from a matching branch |
| `tag:v0.2` | `<v0.2` | commits reachable from a matching tag |
| `date:2026-09` | `~2026-09` | a year, month or day; `2026-09..2026-10`; or `6m`, `2w`, `30d`, `1y` back from now |

- Values match word parts and ignore case. Different qualifiers narrow each other; the same one twice widens (`@carol @dave`).
- A `-` in front of a qualifier hides what it matches: `-@renovate` drops a bot's commits, `@ali -@alina` keeps Alice but not Alina, `-~2026-09` hides September. Search text never takes a `-`: `-v` is searched as typed.
- Free text doesn't hide anything: it marks matches in the graph and the timeline, lists them under the graph, and `n` / `N` jump between them.
- The graph filters as you type, after a short pause; the footer shows the commits and matches left. `Enter` keeps the result, `Esc` goes back to the query you had.
- Suggestions follow what you type; `Tab` takes one. `a`, `b` and `t` open the line with that qualifier started.
- To drop one filter, delete its word (`Ctrl+W`). `c` clears everything, `Esc` closes only the search.
- `A` keeps everyone but dims all commits except one author's.
- `i` opens insights, four pages on `1`–`4`. **Overview**: age, size, languages and top-level directories at HEAD, README and CODEOWNERS. **Activity**: top authors, most-changed files, a heatmap. **People**: contributors joining and leaving per quarter, a weekday × hour rhythm, and the `area:` prefixes of commit subjects. **Branches**: each branch ahead of and behind `main`, merged or stale, and the commits per release tag. Activity and People follow the query; Overview and Branches describe the whole repository.

**What ships next.** `#main -#release-1.30` shows the commits on `main` that the release branch doesn't have yet, the same set as `git log main ^release-1.30`. Swap the branches to see what was fixed only on the release.

## How it works

- **Read-only by construction.** gitree reads the repository through [go-git](https://github.com/go-git/go-git) and has no code path that writes to it. No `git` binary is needed at runtime.
- **One walk over all refs.** On load, gitree walks the history of every branch, remote and tag once — O(commits).
- **Live updates.** [fsnotify](https://github.com/fsnotify/fsnotify) watches `.git`, `HEAD` and the refs. A commit, checkout or fetch in another terminal reloads the view after a 100 ms debounce.
- **Fast on big repositories.** Only the visible rows render, so a keypress costs the same on 100 commits as on 100,000. Git I/O runs off the UI thread. Numbers in [BENCHMARKS.md](BENCHMARKS.md).
- **Insights stay cheap.** Author stats use every commit in view; file statistics read at most the 200 newest. The repository-wide pages read the tree at HEAD (no file contents) and walk the history once per branch and tag shown, about 1 s on kubernetes in the background.

## Compared to other tools

| Tool | Built for | Writes to the repo | Time as an axis |
|---|---|---|---|
| **gitree** | branches, time and authors together | no | histogram + range filter |
| [tig](https://github.com/jonas/tig), [lazygit](https://github.com/jesseduffield/lazygit) | working with a repository | yes | no |
| [serie](https://github.com/lusingander/serie) | a rich `git log --graph` | no | no |
| [keifu](https://github.com/trasta298/keifu) | the branch graph | yes (checkout, merge, rebase) | no |
| [gitstack](https://crates.io/crates/gitstack) | commit stats, author filter | — | activity timeline, `since:` filter |
| [git-visual-timeline](https://pypi.org/project/git-visual-timeline/) | the history of one file | no | heatmap + time filter |

Others draw the graph or chart the activity. gitree does both in one view, and its branch, author and time filters narrow the same graph together.

## Install

On macOS or Linux (amd64, arm64):

```bash
curl -fsSL https://raw.githubusercontent.com/nogo/gitree/main/install.sh | sh
```

Run the same command again to update; it does nothing when you are on the latest release. The script verifies the download against the release's `checksums.txt`, installs to `~/.local/bin` (or wherever `gitree` already is), and uses `sudo` only if that directory is not writable. To read it before running: [install.sh](install.sh).

| Variable | Effect |
|----------|--------|
| `GITREE_VERSION=v1.0.0` | Install a specific release instead of the latest |
| `GITREE_INSTALL_DIR=/usr/local/bin` | Install somewhere else |

```bash
curl -fsSL https://raw.githubusercontent.com/nogo/gitree/main/install.sh | GITREE_VERSION=v1.0.0 sh
```

On Windows, download the zip from the [releases page](https://github.com/nogo/gitree/releases).

Or with Go 1.27+:

```bash
go install github.com/nogo/gitree/cmd/gitree@latest
```

Or from source (uses [mise](https://mise.jdx.dev)):

```bash
git clone https://github.com/nogo/gitree.git && cd gitree
mise run build        # binary in bin/gitree
```

You need a terminal with 256-color support.

## Usage

```bash
gitree                         # current directory
gitree ~/projects/myrepo       # another repository

gitree -b main                 # start filtered to a branch
gitree -a "Alice"              # ... an author
gitree -t v1.0.0               # ... a tag (filters combine, as in the query line)

gitree --version
gitree --check-update          # check for a newer release
```

## Key bindings

`?` inside gitree shows all of these. The footer always shows the keys of the current view.

### Graph

| Key | Action |
|-----|--------|
| `j` / `k`, `↑` / `↓` | Move down / up |
| `Ctrl+d` / `Ctrl+u` | Page down / up |
| `g` / `G` | Top / bottom |
| `Enter` | Open: commit, then file diff |
| `Esc` / `q` | Close the current view; `q` in the graph quits |

### Query and search

| Key | Action |
|-----|--------|
| `/` | Edit the query line |
| `a` / `b` / `t` | Open it with `author:` / `branch:` / `tag:` started |
| `n` / `N` | Next / previous match |
| `Esc` | Close the search, keep the filters |
| `A` | Highlight one author, dim the rest |
| `c` | Clear everything |
| `i` | Toggle insights |
| `1`–`4` | Insights page |
| `?` | Help |

In the query line: `Tab` takes the suggestion, `↑` / `↓` pick one (`PgUp` / `PgDn` scroll a long list), `Ctrl+W` deletes the last word, `Ctrl+U` clears the line, `Enter` applies, `Esc` cancels.

### Timeline

| Key | Action |
|-----|--------|
| `r` | Show / hide the timeline |
| `Tab` | Focus the timeline |
| `h` / `l` | Move cursor |
| `Space` | Set range start, then end |
| `x` | Clear the range |
| `+` / `-` | Zoom in / out |
| `H` / `L` | Pan left / right |
| `Enter`, `Tab`, `Esc` | Back to the graph, range kept |

### Expanded commit and diff

| Key | Action |
|-----|--------|
| `j` / `k` | Next / previous file (expanded), scroll (diff) |
| `Enter` | Open the file's diff |
| `h` / `l` | Previous / next file in the diff |
| `Ctrl+d` / `Ctrl+u`, `g` / `G` | Page and jump in the diff |
| `Esc` / `q` | Close |

## Scope

gitree will not checkout, stage, commit, rebase, push or pull. [docs/project.md](docs/project.md) records the principles and what is out of scope.

## License

MIT
