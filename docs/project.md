# gitree: north star

A terminal tool for **understanding** git history: how branches relate, when something changed, who works where. It complements tig and lazygit; it doesn't replace them.

## Outcome

Someone opens an unfamiliar or busy repository and answers "what happened, when, by whom" in under a minute, and can't change anything by accident.

## Principles

- **Read-only.** gitree never writes to the repository. A feature that needs a write is out of scope (see Non-goals).
- **Clean over cluttered.** Like htop, lazygit and k9s, not tig. Every column and badge earns its space.
- **Information density.** Show data, minimise chrome. The graph is only as wide as the lanes in view.
- **Time is a first-class axis.** The date histogram and range filter set gitree apart; new views should work with them.
- **Live by default.** The view follows the repository through fsnotify, with no manual refresh.
- **Keyboard first.** Vim-style keys, every shortcut in the `h` overlay.

## Non-goals

- Checkout, staging, committing, rebasing, push or pull.
- Being a full git client or a merge tool.

## Constraints

- A keypress costs O(viewport), never O(commits): only visible rows render.
- Loading is a single history walk over all refs, O(commits). Time to first screen: zed (44k commits) 1.2 s, kubernetes (153k) 3.3 s, on the author's MacBook (`mise run measure:rss`).
- Git I/O runs in `tea.Cmd` closures, so the UI never blocks on disk.
- Insights reads file changes for at most the 200 newest commits in view. Author stats use all commits.

## Decisions

- **Inline expansion over modal.** A commit's files open between rows, so the graph stays visible.
- **Filters combine as an intersection.** Branch and tag filters keep the selected heads and their ancestors; author and time filters narrow further.
- **go-git, no git binary.** One static binary, no runtime dependency.

## Open question

- The roadmap below lists "git commands (fetch, pull)", which breaks the read-only principle. Either drop it or allow fetch as the one exception, since it doesn't touch the working tree or local refs.

## Parked ideas

Not planned. An idea moves out of here when it serves the outcome above.

- Workspace discovery and a repo switcher
- Rebase state, reflog view
- Commit-to-commit and branch-to-branch comparison
- Blame from the diff view
- Shallow clone, worktree and submodule awareness
- Stashes in the graph, colour themes, export as SVG/PNG
