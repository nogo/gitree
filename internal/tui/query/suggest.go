package query

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/nogo/gitree/internal/domain"
	"github.com/nogo/gitree/internal/tui/text"
)

// Suggestion is one completion for the last token of the line.
type Suggestion struct {
	Token  string // replaces the last token, e.g. "author:alice"
	Detail string // shown dim beside it, e.g. "1,204 commits"
}

// Source holds the values suggestions come from, ranked by commit count.
// It is built once per repository load, so typing costs O(authors +
// branches + tags), never O(commits).
type Source struct {
	authors  []ranked
	branches []ranked
	tags     []ranked
}

type ranked struct {
	name  string
	lower string
	count int
}

// NewSource collects authors, branches and tags from the repository.
func NewSource(repo *domain.Repository) Source {
	authors := map[string]int{}
	tags := map[string]int{}
	for _, c := range repo.Commits {
		authors[c.Author]++
		for _, t := range c.Tags {
			tags[t]++
		}
	}
	branches := map[string]int{}
	for _, b := range repo.Branches {
		branches[b.Name] = 0
	}
	return Source{authors: rank(authors), branches: rank(branches), tags: rank(tags)}
}

func rank(counts map[string]int) []ranked {
	out := make([]ranked, 0, len(counts))
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, ranked{name, strings.ToLower(name), counts[name]})
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return cmp.Compare(b.count, a.count) })
	return out
}

// Suggest completes the last token of line. A bare word suggests
// qualifiers; a qualifier suggests every value that contains what is typed,
// so the list can scroll through all of them. That is bounded by the
// authors, branches and tags of the repository.
func (s Source) Suggest(line string) []Suggestion {
	if line == "" || strings.HasSuffix(line, " ") {
		return nil
	}
	toks := tokens(line)
	last, not := negated(toks[len(toks)-1])
	sign := ""
	if not {
		sign = "-"
	}
	name, value := splitQualifier(last)
	value = strings.ToLower(unquote(value))
	switch name {
	case "author":
		return values(s.authors, sign+"author:", value, "commits")
	case "branch":
		return values(s.branches, sign+"branch:", value, "")
	case "tag":
		return values(s.tags, sign+"tag:", value, "")
	case "date":
		return dateHints(sign, value)
	}
	// A bare word, or a dash and a word: offer qualifiers, the dashed ones
	// to hide what they match.
	word, dash := strings.CutPrefix(strings.ToLower(last), "-")
	var out []Suggestion
	for _, q := range Qualifiers {
		if word != "" && strings.HasPrefix(q, word) {
			if dash {
				out = append(out, Suggestion{Token: "-" + q + ":", Detail: "hide " + qualifierHelp[q]})
			} else {
				out = append(out, Suggestion{Token: q + ":", Detail: qualifierHelp[q]})
			}
		}
	}
	return out
}

var qualifierHelp = map[string]string{
	"author": "who wrote it  (a: or @)",
	"branch": "reachable from a branch  (b: or #)",
	"tag":    "reachable from a tag  (t: or <)",
	"date":   "when  (d: or ~)",
}

func values(list []ranked, prefix, typed, unit string) []Suggestion {
	var out []Suggestion
	for _, r := range list {
		if !strings.Contains(r.lower, typed) {
			continue
		}
		detail := ""
		if unit != "" {
			detail = text.Count(r.count, "commit", "commits")
		}
		out = append(out, Suggestion{Token: prefix + quote(r.name), Detail: detail})
	}
	return out
}

func dateHints(sign, typed string) []Suggestion {
	hints := []Suggestion{
		{"date:6m", "last 6 months"},
		{"date:2w", "last 2 weeks"},
		{"date:1y", "last year"},
		{"date:2024", "a year"},
		{"date:2024-03", "a month"},
		{"date:2024-01..2024-06", "a range"},
	}
	var out []Suggestion
	for _, h := range hints {
		if strings.HasPrefix(h.Token, "date:"+typed) {
			h.Token = sign + h.Token
			out = append(out, h)
		}
	}
	return out
}

// ReplaceLast swaps the last token of line for token and adds a space, so
// typing continues with the next token. A qualifier alone ("author:") gets
// no space: its value comes next.
func ReplaceLast(line, token string) string {
	start, quoted := 0, false
	for i, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ' ' && !quoted:
			start = i + 1
		}
	}
	line = line[:start] + token
	if !strings.HasSuffix(token, ":") {
		line += " "
	}
	return line
}
