# Coding standards

Base: [Effective Go](https://go.dev/doc/effective_go), [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), [Bubble Tea](https://github.com/charmbracelet/bubbletea) conventions. Where this file is silent, they apply.

## Check

`mise run check`: gofmt check, `go mod tidy -diff`, `go vet`, `go fix -diff` (modernizers), tests, build. It changes no files; `mise run fmt` fixes formatting. Gap: `mise run lint` (golangci-lint 2.15.0, pinned) has no config and isn't part of check.

## Measure

- `go run github.com/uudashr/gocognit/cmd/gocognit@v1.2.0 -over 15 cmd internal`: cognitive complexity.
- `go run github.com/mibk/dupl@v1.0.0 -t 100 -plumbing cmd internal`: duplication.
- `go test -bench=. -benchmem ./internal/git ./internal/tui/graph`: load and render cost, compared with [BENCHMARKS.md](BENCHMARKS.md).
- `GITREE_FOOTPRINT_REPO=<repo> mise run measure:rss`: live heap after each step of a scripted session (load, insights, 5 reloads) and peak RSS. Reference: `~/Development/tests/zed` (44k commits). Budget: none yet.
- Mutation: `GOFLAGS=-count=1 go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.5.0 unleash ./internal/<pkg>`. Without `-count=1`, cached test runs make every mutant look uncovered.
- Flakiness: `go test -race -count=3 -shuffle=on ./...`.
- History: `git log --name-only --format= | grep '\.go$' | sort | uniq -c | sort -rn | head`.

## Go

### Structure
- `internal/domain` holds types and the `GitReader` interface; `internal/git` implements it with go-git.
- `internal/tui/<feature>` is one package per view component (`list`, `graph`, `histogram`, `insights`, `diff`, `search`, `filter`). `internal/tui` composes them in `Model`.
- Sub-models are value types with `Update(msg) (Model, ...)` that return the new value; the root stores the result.
- I/O runs inside `tea.Cmd` closures that capture values, never `m` itself, and reports back through a `...Msg` type in `messages.go`.
- Rendering per keypress is O(viewport), not O(commits) (BENCHMARKS.md, issue 2).

- Modern stdlib idioms: `slices`, `maps` and `cmp` over `sort`, built-in `min`/`max`, range over int. `go fix` keeps this; check fails on its diff.

### Naming
- Constructors are `New` / `NewX`. Messages end in `Msg`. Booleans read as predicates: `IsFocused`, `HasSelection`, `...Active`.
- Test files sit next to their code; benchmarks go in `*_bench_test.go`.

### Errors
- Load errors go back in the message's `Err` field. The UI degrades (empty diff, file-list error state) and doesn't crash.

### Tests
- Table-driven with `t.Run` (see `list/time_test.go`, `graph/lanes_test.go`).
- Tests build `domain` values in code; there are no fixtures on disk.

### Dependencies
- Charmbracelet stack, go-git, fsnotify. A new direct dependency needs a reason that the stdlib can't cover.

## Overrides

None yet.
