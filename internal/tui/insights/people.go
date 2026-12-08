package insights

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

// Insights over the commits in view: they follow the query like the author
// stats and the heatmap do.

const (
	maxQuarterRows = 8
	maxAreaRows    = 10
	maxAreaLen     = 30 // a longer "prefix:" is a sentence, not an area
)

// Quarter is who worked in one calendar quarter.
type Quarter struct {
	Year, Q int
	Active  int // distinct authors with a commit in the quarter
	New     int // authors whose first commit in view falls in it
	Gone    int // authors whose last commit in view falls in it; 0 for the newest quarter
}

// Rhythm counts commits by weekday (Monday first) and hour, in each
// committer's own time zone: it shows working habits, not one clock.
type Rhythm [7][24]int

// Area is a subject prefix like "tui:" and how much it was used.
type Area struct {
	Name    string
	Commits int
	Last    time.Time
}

// AreaReport is the areas found and how many commits carry one.
type AreaReport struct {
	Rows     []Area
	Prefixed int
	Total    int
}

// ComputeQuarters returns the newest quarters first.
func ComputeQuarters(commits []domain.Commit) []Quarter {
	if len(commits) == 0 {
		return nil
	}
	type span struct{ first, last int }
	authors := map[string]*span{}
	active := map[int]map[string]struct{}{}
	for _, c := range commits {
		k := quarterKey(c.Date)
		if active[k] == nil {
			active[k] = map[string]struct{}{}
		}
		active[k][c.Email] = struct{}{}
		if s, ok := authors[c.Email]; ok {
			s.first, s.last = min(s.first, k), max(s.last, k)
		} else {
			authors[c.Email] = &span{k, k}
		}
	}
	keys := slices.Sorted(maps.Keys(active))
	slices.Reverse(keys)
	newest := keys[0]
	keys = keys[:min(len(keys), maxQuarterRows)]

	out := make([]Quarter, len(keys))
	for i, k := range keys {
		out[i] = Quarter{Year: k / 4, Q: k%4 + 1, Active: len(active[k])}
	}
	index := make(map[int]int, len(keys))
	for i, k := range keys {
		index[k] = i
	}
	for _, s := range authors {
		if i, ok := index[s.first]; ok {
			out[i].New++
		}
		if i, ok := index[s.last]; ok && s.last != newest {
			out[i].Gone++
		}
	}
	return out
}

func quarterKey(t time.Time) int {
	return t.Year()*4 + (int(t.Month())-1)/3
}

// ComputeRhythm counts commits by weekday and hour.
func ComputeRhythm(commits []domain.Commit) Rhythm {
	var r Rhythm
	for _, c := range commits {
		day := (int(c.Date.Weekday()) + 6) % 7 // Monday = 0
		r[day][c.Date.Hour()]++
	}
	return r
}

// ComputeAreas counts subject prefixes. "tui: fix x" is area tui; a
// conventional "fix(api): x" is area api, while a bare "fix: x" is area fix,
// because the type is all it says.
func ComputeAreas(commits []domain.Commit) AreaReport {
	r := AreaReport{Total: len(commits)}
	byName := map[string]*Area{}
	for _, c := range commits {
		name, ok := area(c.Message)
		if !ok {
			continue
		}
		r.Prefixed++
		a := byName[name]
		if a == nil {
			a = &Area{Name: name}
			byName[name] = a
		}
		a.Commits++
		if c.Date.After(a.Last) {
			a.Last = c.Date
		}
	}
	for _, a := range byName {
		r.Rows = append(r.Rows, *a)
	}
	slices.SortFunc(r.Rows, func(a, b Area) int {
		return cmp.Or(cmp.Compare(b.Commits, a.Commits), cmp.Compare(a.Name, b.Name))
	})
	r.Rows = r.Rows[:min(len(r.Rows), maxAreaRows)]
	return r
}

func area(subject string) (string, bool) {
	prefix, _, ok := strings.Cut(subject, ": ")
	if !ok || prefix == "" || len(prefix) > maxAreaLen || strings.ContainsAny(prefix, " \t") {
		return "", false
	}
	prefix = strings.TrimSuffix(prefix, "!") // "feat!:" marks a breaking change
	if open := strings.IndexByte(prefix, '('); open >= 0 && strings.HasSuffix(prefix, ")") {
		if scope := prefix[open+1 : len(prefix)-1]; scope != "" {
			prefix = scope
		}
	}
	return strings.ToLower(prefix), prefix != ""
}
