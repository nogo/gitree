# Security

## Trust model

gitree is read-only and runs as the user, so the only attacker is whoever wrote the repository it opens: a cloned project, a fork, a pull request branch. The repository is untrusted input. The user, the terminal and the command line are trusted.

## What the repository controls

Commit messages, author names and emails, ref names, file paths and file contents. git accepts ESC and other control bytes in all of them, and go-git lists ref names from `packed-refs` without checking them.

## Threats and defences

| Threat | Defence |
|---|---|
| Terminal escape injection: CSI/OSC sequences clear the screen, fake rows, set the title, plant OSC 8 links, write the clipboard (OSC 52) | `internal/git/printable.go` replaces every control character, C1 code and invalid UTF-8 byte with U+FFFD at load. `TestHostileRepository` renders a hostile repository in every view and fails on any byte that isn't lipgloss's own SGR. |
| Bidi controls reorder text, so a name or path reads as something else (CVE-2021-42574) | The same cleaning replaces U+202A–U+202E, U+2066–U+2069, U+200E/F and U+061C. |
| Crafted objects, pack indexes, ref names or symlinks crash gitree, exhaust memory or escape `.git` | go-git and go-billy are kept current; `govulncheck ./...` before each release. |
| Writing to the repository | gitree never writes ([project.md](project.md)). |

## Known limits

- go-git refuses to diff a commit whose directory names hold C0 control characters. Its file list shows the error state; nothing reaches the terminal.
- The repository path and directory name in the header come from the user, not the repository, and are not cleaned.
