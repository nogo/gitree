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
> ●      main Add refunds table                                         Bob      2w ago  659793a
  │ ●    feature/refunds Add refund endpoint                          Carol      3w ago  1c9fccc
  ●─┘    Rotate signing keys                                           Dave       Nov 2  8724973
  ●─┐    <v0.3.0> Merge branch 'feature/web-checkout'                 Alice      Oct 14  ff00f10
  │ ●    feature/web-checkout Show order summary                       Erin      Oct 12  6999287
  ● │    Add request logging                                          Alice       Oct 9  bf4235c
  │ ●    Validate card form                                            Erin       Oct 6  a623032
  ● │    Add migration runner                                           Bob       Oct 5  a2c72c5
  │ ●    Add checkout page                                             Erin       Oct 2  221d006
  ●─┐    <v0.2.0> Merge branch 'feature/payments'                     Alice      Sep 25  18d2f31
  ●─│─┐  Merge branch 'fix/auth'                                      Alice      Sep 22  a21726c
  │ │ ●  fix/auth Fix token expiry check                               Dave      Sep 20  a7223f7
  │ ● │  feature/payments Retry failed payment webhooks               Carol      Sep 18  d1625ba
  ●─│─┘  Index orders by customer                                       Bob      Sep 16  9d9e408
  │ ●    Add payment provider client                                  Carol      Sep 15  4f8aedc
  ●─┘    <v0.1.0> Add orders schema                                     Bob       Sep 8  d4e65bf
  ●      Add HTTP server                                              Alice       Sep 3  e836d07
  ●      Initial project skeleton                                     Alice       Sep 1  5bcdf1d
────────────────────────────────────────────────────────────────────────────────────────────────
  Sep 01 '26 Sep 15 '26               Oct 06 '26               Oct 27 '26           Nov 17 '26
  ⣤       ⣀       ⣿       ⣤        ⣤       ⣶       ⣀                ⣀               ⣀        ⣀
  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
● 18/18 commits        [i]nsights [h]elp [/]search [a]uthor [b]ranch [t]ag [r]ange [c]lear [q]
```

Top to bottom: the commit graph with branch heads and `<tags>`, the date histogram of commit density, and the status bar (`●` means gitree is watching the repository for changes).

## How you use it

### What happened — the graph

Each lane is a branch; `┐` and `┘` show where branches fork and merge. The graph is only as wide as the lanes in view, so the messages keep their space. Press `Enter` on a commit to open its files inline, without losing your place in the graph:

```
> ● │    Add request logging                                          Alice       Oct 9  bf4235c
  │ │   ╔════════════════════════════════════════════════════════════════════════════════════╗
  │ │   ║ Commit: bf4235cd02f…                                                               ║
  │ │   ║ Author: Alice                                                                      ║
  │ │   ╟────────────────────────────────────────────────────────────────────────────────────╢
  │ │   ║ Files (1)  +1 -0                                                                   ║
  │ │   ║ > M api/server.go                                                  +1 -0           ║
  │ │   ╚══════════════════════ [j/k] file  [Enter] diff  [Esc] close ═══════════════════════╝
  │ ●    Validate card form                                            Erin       Oct 6  a623032
```

`Enter` on a file opens its diff with syntax highlighting; `h` / `l` step through the commit's files.

### When — the timeline

The histogram shows when work happened. `Tab` focuses it, `[` and `]` set the start and end of a range, and the graph narrows to that window as you set it. `Enter` zooms the histogram to the range, `+` / `-` zoom, `H` / `L` pan.

### By whom — filters and insights

- `a` filters to one or more authors; `A` keeps everyone but dims all commits except one author's.
- `b` and `t` filter to branches or tags *and their ancestors*, so you see what a branch actually contains.
- `/` searches messages and hashes; `n` / `N` jump between matches.
- `i` opens insights: top authors, most-changed files, and an activity heatmap for the commits in view.

Filters combine: branch `feature/payments` + author Carol + September shows exactly Carol's September work on payments. `c` clears them all.

## How it works

- **Read-only by construction.** gitree reads the repository through [go-git](https://github.com/go-git/go-git) and has no code path that writes to it. No `git` binary is needed at runtime.
- **One walk over all refs.** On load, gitree walks the history of every branch, remote and tag once — O(commits).
- **Live updates.** [fsnotify](https://github.com/fsnotify/fsnotify) watches `.git`, `HEAD` and the refs. A commit, checkout or fetch in another terminal reloads the view after a 100 ms debounce.
- **Fast on big repositories.** Only the visible rows render, so a keypress costs the same on 100 commits as on 100,000. Git I/O runs off the UI thread. Numbers in [BENCHMARKS.md](BENCHMARKS.md).
- **Insights stay cheap.** Author stats use every commit in view; file statistics read at most the 200 newest.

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
| `GITREE_VERSION=v0.4.1` | Install a specific release instead of the latest |
| `GITREE_INSTALL_DIR=/usr/local/bin` | Install somewhere else |

```bash
curl -fsSL https://raw.githubusercontent.com/nogo/gitree/main/install.sh | GITREE_VERSION=v0.4.1 sh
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
gitree -t v1.0.0               # ... a tag (filters combine)

gitree --version
gitree --check-update          # check for a newer release
```

## Key bindings

`h` inside gitree shows all of these.

### Graph

| Key | Action |
|-----|--------|
| `j` / `k`, `↑` / `↓` | Move down / up |
| `Ctrl+d` / `Ctrl+u` | Page down / up |
| `g` / `G` | Top / bottom |
| `Enter` | Expand commit |
| `Esc` | Collapse, close |
| `q` | Quit |

### Filter and search

| Key | Action |
|-----|--------|
| `b` / `a` / `t` | Filter by branch / author / tag |
| `A` | Highlight one author, dim the rest |
| `/` | Search messages and hashes |
| `n` / `N` | Next / previous match |
| `c` | Clear all filters |
| `i` | Toggle insights |
| `h` | Help |

In a filter list: `Space` toggles an entry, `a` selects all, `n` selects none, `Enter` applies, `Esc` cancels. Nothing checked means no filter.

### Timeline

| Key | Action |
|-----|--------|
| `r` | Show / hide histogram |
| `Tab` | Focus histogram |
| `h` / `l` | Move cursor |
| `[` / `]` | Set range start / end |
| `Space` | Start or extend a selection at the cursor |
| `+` / `-` | Zoom in / out |
| `H` / `L` | Pan left / right |
| `Enter` | Zoom to the range |
| `Esc` | Clear range, back to graph |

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
