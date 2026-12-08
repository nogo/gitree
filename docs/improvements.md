# Improvements

Technical improvements parked for later. Product ideas live in [project.md](project.md).

## Performance

Measured with `mise run measure:rss`, which reports before/after numbers for any attempt.

- **Progressive loading.** Show the first screen after the newest ~1,000 commits (~0.1 s), then swap in the full history when the background load finishes. The remaining kubernetes load (~3 s) is go-git decoding every commit, so this is the only lever on time to first screen left inside go-git. Costs: the top rows can reorder at the swap, because topological order is final only with all commits. Until then, filters, search and counts see part of the history. Open: does search wait for the full load or run on the partial one? `LoadCommits(limit)` loads everything and truncates today; this needs an early stop in the walk.
- **Hashes as `[20]byte`.** Commit and parent hashes are 40-char hex strings: ~17 MB of ~134 MB live on kubernetes, plus their map keys and the hex encoding during load. Raw bytes are less than half the size. Cost: `domain.Commit` changes, which touches every package.
