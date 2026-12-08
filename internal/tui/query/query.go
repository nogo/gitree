// Package query is the query line: one string that holds every filter and
// the search text, e.g. `author:ali date:2023 branch:rel flaky`.
//
// Qualifiers filter the graph; free text jumps between matches. Different
// qualifiers narrow each other; the same qualifier twice widens
// (author:alice author:bob shows both). A qualifier with a leading - hides
// what it matches (-author:bot). Every value matches word parts, ignoring
// case. Free text never takes -: "-v" is searched as typed.
package query

import (
	"fmt"
	"strings"
	"time"
)

// Query is a parsed query line. Values keep the case they were typed in, so
// the footer shows them that way; matching ignores case.
type Query struct {
	Filter          // commits to keep
	Not    Filter   // commits to hide, from -qualifiers
	Text   []string // free-text terms, each must match the message or hash
}

// Filter is one set of qualifier values.
type Filter struct {
	Authors  []string // word parts of author name or email
	Branches []string // word parts of branch names
	Tags     []string // word parts of tag names
	Date     *Date    // nil = no date filter
}

// IsEmpty reports whether f has no values.
func (f Filter) IsEmpty() bool {
	return len(f.Authors) == 0 && len(f.Branches) == 0 && len(f.Tags) == 0 && f.Date == nil
}

// Date is a half-open time range [Start, End). A zero bound is open. Raw is
// the value as typed, so the query reads back the way it was written.
type Date struct {
	Start, End time.Time
	Raw        string
}

// qualifier maps every spelling of a qualifier to its long name.
var qualifier = map[string]string{
	"author:": "author", "a:": "author", "@": "author",
	"branch:": "branch", "b:": "branch", "#": "branch",
	"tag:": "tag", "t:": "tag", "<": "tag",
	"date:": "date", "d:": "date", "~": "date",
}

// Qualifiers lists the long names in the order the query line shows them.
var Qualifiers = []string{"author", "branch", "tag", "date"}

// negated strips the - of a negated qualifier. Free text keeps its dash.
func negated(token string) (string, bool) {
	if rest, ok := strings.CutPrefix(token, "-"); ok {
		if name, _ := splitQualifier(rest); name != "" {
			return rest, true
		}
	}
	return token, false
}

// splitQualifier returns the long qualifier name and value of a token, or
// "" when the token is free text.
func splitQualifier(token string) (name, value string) {
	for prefix, long := range qualifier {
		if strings.HasPrefix(strings.ToLower(token), prefix) {
			return long, token[len(prefix):]
		}
	}
	return "", token
}

// Parse reads a query line. now anchors relative dates like 6m.
func Parse(line string, now time.Time) (Query, error) {
	var q Query
	for _, token := range tokens(line) {
		token, not := negated(token)
		f := &q.Filter
		if not {
			f = &q.Not
		}
		name, value := splitQualifier(token)
		value = unquote(value)
		if value == "" {
			continue // a qualifier still being typed
		}
		switch name {
		case "author":
			f.Authors = append(f.Authors, value)
		case "branch":
			f.Branches = append(f.Branches, value)
		case "tag":
			f.Tags = append(f.Tags, value)
		case "date":
			d, err := ParseDate(value, now)
			if err != nil {
				return Query{}, err
			}
			f.Date = &d // the last date wins: two ranges can't widen
		default:
			q.Text = append(q.Text, value)
		}
	}
	return q, nil
}

// String writes the query in long form, the way the footer shows it:
// what is kept, then what is hidden, then the search text.
func (q Query) String() string {
	parts := q.Filter.words("")
	parts = append(parts, q.Not.words("-")...)
	for _, t := range q.Text {
		parts = append(parts, quote(t))
	}
	return strings.Join(parts, " ")
}

func (f Filter) words(sign string) []string {
	var parts []string
	add := func(name string, values []string) {
		for _, v := range values {
			parts = append(parts, sign+name+":"+quote(v))
		}
	}
	add("author", f.Authors)
	add("branch", f.Branches)
	add("tag", f.Tags)
	if f.Date != nil {
		parts = append(parts, sign+"date:"+f.Date.Raw)
	}
	return parts
}

// Filters returns the query without its search text.
func (q Query) Filters() Query {
	q.Text = nil
	return q
}

// IsFiltered reports whether any qualifier narrows the commits.
func (q Query) IsFiltered() bool {
	return !q.Filter.IsEmpty() || !q.Not.IsEmpty()
}

// tokens splits on spaces; double quotes keep spaces inside a token
// (author:"jane doe"). An unclosed quote runs to the end.
func tokens(line string) []string {
	runes := []rune(line)
	var out []string
	for _, sp := range spans(runes) {
		out = append(out, string(runes[sp[0]:sp[1]]))
	}
	return out
}

// spans returns the [start, end) rune positions of each token.
func spans(runes []rune) [][2]int {
	var out [][2]int
	start, quoted := -1, false
	for i, r := range runes {
		if r == '"' {
			quoted = !quoted
		}
		switch {
		case r == ' ' && !quoted:
			if start >= 0 {
				out = append(out, [2]int{start, i})
				start = -1
			}
		case start < 0:
			start = i
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, len(runes)})
	}
	return out
}

func unquote(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, `"`, ""))
}

func quote(s string) string {
	if strings.Contains(s, " ") {
		return `"` + s + `"`
	}
	return s
}

// ParseDate reads a date value:
//
//	2023                  the year
//	2023-03, 2023-03-14   the month, the day
//	2023-01..2023-06      from the start of the first to the end of the last
//	2023-01.., ..2023-06  open on one side
//	6m, 2w, 30d, 1y       the last N months, weeks, days or years
func ParseDate(value string, now time.Time) (Date, error) {
	d := Date{Raw: value}
	if from, to, isRange := strings.Cut(value, ".."); isRange {
		if from == "" && to == "" {
			return Date{}, dateError(value)
		}
		if from != "" {
			start, _, err := period(from, now)
			if err != nil {
				return Date{}, err
			}
			d.Start = start
		}
		if to != "" {
			_, end, err := period(to, now)
			if err != nil {
				return Date{}, err
			}
			d.End = end
		}
		if !d.Start.IsZero() && !d.End.IsZero() && !d.Start.Before(d.End) {
			return Date{}, fmt.Errorf("date: %q ends before it starts", value)
		}
		return d, nil
	}
	start, end, err := period(value, now)
	if err != nil {
		return Date{}, err
	}
	d.Start, d.End = start, end
	return d, nil
}

// period returns the range one value covers: a year, month or day, or the
// time from N units ago until open end.
func period(value string, now time.Time) (start, end time.Time, err error) {
	if n, unit, ok := relative(value); ok {
		switch unit {
		case 'd':
			return now.AddDate(0, 0, -n), time.Time{}, nil
		case 'w':
			return now.AddDate(0, 0, -7*n), time.Time{}, nil
		case 'm':
			return now.AddDate(0, -n, 0), time.Time{}, nil
		case 'y':
			return now.AddDate(-n, 0, 0), time.Time{}, nil
		}
	}
	for _, f := range []struct {
		layout     string
		y, m, days int
	}{
		{"2006-01-02", 0, 0, 1},
		{"2006-01", 0, 1, 0},
		{"2006", 1, 0, 0},
	} {
		if len(value) != len(f.layout) {
			continue
		}
		if t, perr := time.ParseInLocation(f.layout, value, now.Location()); perr == nil {
			return t, t.AddDate(f.y, f.m, f.days), nil
		}
	}
	return time.Time{}, time.Time{}, dateError(value)
}

// relative reads "6m"-style values.
func relative(value string) (n int, unit byte, ok bool) {
	if len(value) < 2 {
		return 0, 0, false
	}
	unit = value[len(value)-1]
	if !strings.ContainsRune("dwmy", rune(unit)) {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(value[:len(value)-1], "%d", &n); err != nil || n <= 0 ||
		fmt.Sprint(n) != value[:len(value)-1] {
		return 0, 0, false
	}
	return n, unit, true
}

func dateError(value string) error {
	return fmt.Errorf("date: can't read %q (try 2023, 2023-03, 2023-01..2023-06, 6m)", value)
}

// FormatDay writes a day the way ParseDate reads it.
func FormatDay(t time.Time) string {
	return t.Format("2006-01-02")
}

// Span writes the range as dates, with the end day inclusive:
// "Jan 01 '23 → Dec 31 '23". Open ends read "first commit" and "now".
func (d Date) Span() string {
	from, to := "first commit", "now"
	if !d.Start.IsZero() {
		from = d.Start.Format("Jan 02 '06")
	}
	if !d.End.IsZero() {
		to = d.End.Add(-time.Nanosecond).Format("Jan 02 '06")
	}
	return from + " → " + to
}
