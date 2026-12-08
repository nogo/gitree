# Decisions

Settled choices and why. Change one only on purpose, and change it here.

## Architecture

- **go-git, no git binary.** One static binary, no runtime dependency.
- **Inline expansion over modal.** A commit's files open between rows, so the graph stays visible.
- **Charm stack on `charm.land/*/v2`.** The `github.com/charmbracelet` v1 modules are deprecated. lipgloss v2 always emits colour; the tea renderer downsamples it to the terminal.

## Filtering and search

- **One query line for filters and search.** `/` opens a single line, e.g. `author:ali date:2023 branch:rel flaky`. One component instead of a separate overlay per filter; the filter views it replaced are gone.
- **Qualifiers:** `author:` `branch:` `tag:` `date:`, with the short keys `a:` `b:` `t:` `d:` and the symbols `@` `#` `<` `~`. The footer always shows the long form, so people learn it.
- **Values match word parts, ignoring case.** `ali` finds Alice and Alina; `rel` finds every `release-*` branch.
- **Filters combine as an intersection.** Different qualifiers narrow each other; branch and tag keep the matching heads and their ancestors. The same qualifier twice widens (`@alice @bob`). Two dates can't widen, so the last one wins.
- **`-` in front of a qualifier hides what it matches.** `-@bot`, `@ali -@alina`, `-~2023`. A commit stays when every qualifier keeps it and no `-`qualifier matches it. It replaces unchecking entries in the old author list. `-branch:` gives `git log main ^release` as `#main -#release`: what ships next.
- **Search text never takes `-`.** People search for `-v` or `--force`; a leading dash in free text is searched as typed. A `-` value that matches nothing hides nothing.
- **A filter that matches nothing shows 0 commits.** A typo is visible instead of silently showing everything. This includes the `-b` / `-a` / `-t` flags.
- **Free text jumps, it never filters.** Matches are marked, `n` / `N` move between them, and the graph stays whole so each match keeps its branch context. The search runs only on the commits the qualifiers leave.
- **Hashes match by prefix.** So a word like "add" doesn't hit every hash that contains it.
- **The query is the only filter state.** Clearing one filter means deleting its word (`Ctrl+W`); there is no separate `clear` command. `c` clears everything, and its hint shows in every graph footer, including while a search is active. In the query line `Ctrl+U` clears the line and `Enter` applies the empty query. `Esc` in the graph closes the search and keeps the filters.
- **Suggestions follow the last word.** A bare word suggests qualifiers; a qualifier suggests every matching value, ranked by commit count, in a 6-row window that scrolls (`↑` / `↓`, `PgUp` / `PgDn`). `a` / `b` / `t` open the line with that qualifier started.
- **Nothing is picked until you pick.** `↑` / `↓` pick a suggestion and `Enter` applies the line with it; `Tab` takes the picked one, or the first, and keeps typing. Without a pick, `Enter` applies what you typed, so `@ali` stays a word part instead of becoming the top author.
- **The query filters live, 150 ms after typing stops.** It runs in a background command on a snapshot of the repository; a result for older text is dropped. A line that can't be read yet, like a half-typed date, keeps the last result. `Enter` applies at once and closes; `Esc` restores the query from before the line opened.
- **Typing stays cheap on large repositories.** The commit index is built once per load and the last 8 branch and tag walks are remembered (a bool per commit each), so changing the author part after `#master` doesn't walk the history again. Search compares without copying messages.
- **Progress shows where you look.** While the line is open, the footer beside it shows a spinner, then the commits and matches in view. Insights loading shows in the footer too, not only in the header.
- **One colour scheme for queries** in the query line, the footer and the result panel: qualifier dim, value bright, a hiding `-qualifier` red, search text in the pink of the match marks.
- **A result list under the graph.** It shows the matches around the current one, so the next target is visible before jumping, on large repositories where it is thousands of rows away. It doesn't take focus: `j` / `k` stay on the graph.

## Insights

- **Pages on `1`–`4`: Overview, Activity, People, Branches.** One screen can't hold them all; the tab line names the keys, so the footer doesn't have to.
- **Activity and People follow the query; Overview and Branches don't.** "Is this branch merged" has one answer per repository. The repository-wide pages are computed once per load, not per keystroke.
- **Cheap only: no diffs beyond the 200 newest commits.** Branch health, releases, contributor flow, rhythm and areas come from the loaded commits; the overview reads the tree at HEAD without file contents.
- **The base branch is `main`, then `master`, then the checked-out branch;** of a local branch and its `origin/` twin, the newer head, so a stale local `main` doesn't make every remote branch look far ahead.
- **Stale means 90 days without a commit before the repository's newest commit,** not before today, so an old clone doesn't mark every branch stale. Ages shown are from today.
- **Releases compare a tag with the newest tag in its own history,** like `git describe`, so a patch tag on a release branch counts its own commits.
- **An area is the subject prefix before `: `,** the scope for `type(scope):`, and the type for a bare `fix:`.

## Timeline

- **The timeline picks visually, the query holds the range.** The range writes `date:…` as whole days into the query; a typed `date:` highlights the bars it overlaps. The footer shows the exact days, not the coarser bars.
- **One bar per column, height linear in the commit count.** Bars touch, so the timeline reads as a curve; a bin spans at least a day, because the range is written as whole days. A log scale was dropped: on a busy repository like kubernetes every bar reached full height. Linear lets one busy period push quiet ones down to the lowest bar, which still shows.
- **Search matches show as marks on the timeline,** so you see when matches happened, not just where.
- **Leaving the timeline keeps the range.** `Enter`, `Tab`, `Esc` and `q` go back to the graph; `x` clears the range. Zoom-to-range on `Enter` was dropped as redundant.
- **`Space` sets a range: one end, then the other.** It replaced `[` and `]`: one key, both ends set where the cursor is, in either direction. The first press already filters to its bin; the footer shows `[space]start/end`, and `[space]end` while one end is set. Leaving the timeline forgets a half-set range.

## Keys and navigation

- **Enter goes in, Esc goes out.** Graph → commit → diff and back. `q` closes the current view and quits only from the graph.
- **Help is `?`**, so `h` can mean left, as vim users expect.
- **A key may mean different things in different views** when the footer hints say what it does there.
- **The footer always shows the current view's keys,** including `[tab]timeline`. `r` is labelled for what it does: show or hide the timeline.

## Security

- **The repository is untrusted input** ([security.md](security.md)). Text from it is cleaned once, in `internal/git` where it's loaded, so every view is covered and rendering stays O(viewport).
- **Control characters become U+FFFD.** C0, DEL, C1, bidi controls and invalid UTF-8. It is one cell wide, so column maths stays right, and visible, so tampering shows. `^[` notation was rejected: two cells and it reads like content. Dropping was rejected: it hides the attack.
- **Tabs become a space in one-row fields; a CR is dropped.** CRLF commits are common, and a lone CR could only move the cursor back. A full message and a diff keep newlines and tabs.
- **A file change carries its raw path for the diff lookup; the cleaned path is only shown.** Two raw paths can clean to the same text, and comparing cleaned paths would open one file's diff for the other.
