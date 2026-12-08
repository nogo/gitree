package query

import (
	"reflect"
	"testing"
	"time"

	"github.com/nogo/gitree/internal/domain"
)

var now = time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestParse(t *testing.T) {
	tests := []struct {
		line string
		want Query
	}{
		{"", Query{}},
		{"author:Ali", Query{Authors: []string{"Ali"}}},
		{"a:ali @bob", Query{Authors: []string{"ali", "bob"}}},
		{"branch:rel #main b:dev", Query{Branches: []string{"rel", "main", "dev"}}},
		{"tag:v1 <v2 t:v3", Query{Tags: []string{"v1", "v2", "v3"}}},
		{`author:"jane doe" fix`, Query{Authors: []string{"jane doe"}, Text: []string{"fix"}}},
		{"Flaky  TEST", Query{Text: []string{"Flaky", "TEST"}}},
		{"author: fix", Query{Text: []string{"fix"}}}, // a qualifier still being typed
		{"http://x", Query{Text: []string{"http://x"}}},
		{"-@bot -#rel", Query{Not: Filter{Authors: []string{"bot"}, Branches: []string{"rel"}}}},
		{"@ali -author:alina", Query{Authors: []string{"ali"}, Not: Filter{Authors: []string{"alina"}}}},
		{"-v --force -", Query{Text: []string{"-v", "--force", "-"}}}, // search keeps its dashes
	}
	for _, tc := range tests {
		t.Run(tc.line, func(t *testing.T) {
			got, err := Parse(tc.line, now)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParse_LastDateWins(t *testing.T) {
	q, err := Parse("~2023 date:2024", now)
	if err != nil {
		t.Fatal(err)
	}
	if q.Date.Raw != "2024" {
		t.Errorf("date = %q, want 2024", q.Date.Raw)
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		value      string
		start, end time.Time
	}{
		{"2023", day(2023, 1, 1), day(2024, 1, 1)},
		{"2023-03", day(2023, 3, 1), day(2023, 4, 1)},
		{"2023-03-14", day(2023, 3, 14), day(2023, 3, 15)},
		{"2023-01..2023-06", day(2023, 1, 1), day(2023, 7, 1)},
		{"2023-01..", day(2023, 1, 1), time.Time{}},
		{"..2023-06-30", time.Time{}, day(2023, 7, 1)},
		{"30d", now.AddDate(0, 0, -30), time.Time{}},
		{"2w", now.AddDate(0, 0, -14), time.Time{}},
		{"6m", now.AddDate(0, -6, 0), time.Time{}},
		{"1y", now.AddDate(-1, 0, 0), time.Time{}},
	}
	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			d, err := ParseDate(tc.value, now)
			if err != nil {
				t.Fatal(err)
			}
			if !d.Start.Equal(tc.start) || !d.End.Equal(tc.end) {
				t.Errorf("range = [%v, %v), want [%v, %v)", d.Start, d.End, tc.start, tc.end)
			}
		})
	}
}

func TestParseDate_Rejects(t *testing.T) {
	for _, v := range []string{"..", "2023-13", "23", "6x", "0m", "-3d", "2024..2023", "yesterday"} {
		if _, err := ParseDate(v, now); err == nil {
			t.Errorf("ParseDate(%q) accepted", v)
		}
	}
}

func TestString_WritesLongFormThatParsesBack(t *testing.T) {
	q, err := Parse(`~6m flaky @ali -@bot #rel <v1 author:"jane doe" -~2024`, now)
	if err != nil {
		t.Fatal(err)
	}
	want := `author:ali author:"jane doe" branch:rel tag:v1 date:6m -author:bot -date:2024 flaky`
	if got := q.String(); got != want {
		t.Fatalf("String = %q, want %q", got, want)
	}
	again, err := Parse(q.String(), now)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, q) {
		t.Errorf("round trip = %+v, want %+v", again, q)
	}
}

func TestSuggest(t *testing.T) {
	src := NewSource(&domain.Repository{
		Commits: []domain.Commit{
			{Author: "Alina"}, {Author: "Alice"}, {Author: "Alice"}, {Author: "Bob"},
			{Author: "Jane Doe", Tags: []string{"v1.30.0"}},
		},
		Branches: []domain.Branch{{Name: "main"}, {Name: "release-1.30"}},
	})
	tests := []struct {
		line string
		want []string
	}{
		{"", nil},
		{"fix ", nil},
		{"au", []string{"author:"}},
		{"fix ", nil},
		{"zz", nil},
		{"@ALI", []string{"author:Alice", "author:Alina"}}, // ranked by commits
		{"author:doe", []string{`author:"Jane Doe"`}},
		{"#rel", []string{"branch:release-1.30"}},
		{"<30", []string{"tag:v1.30.0"}},
		{"~6", []string{"date:6m"}},
		{"-@ALI", []string{"-author:Alice", "-author:Alina"}},
		{"-au", []string{"-author:"}},
		{"-~6", []string{"-date:6m"}},
		{"-v", nil},
	}
	for _, tc := range tests {
		t.Run(tc.line, func(t *testing.T) {
			var got []string
			for _, s := range src.Suggest(tc.line) {
				got = append(got, s.Token)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Suggest(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

func TestReplaceLast(t *testing.T) {
	tests := []struct{ line, token, want string }{
		{"au", "author:", "author:"},
		{"fix @ali", "author:Alice", "fix author:Alice "},
		{`author:"jane d`, `author:"Jane Doe"`, `author:"Jane Doe" `},
	}
	for _, tc := range tests {
		if got := ReplaceLast(tc.line, tc.token); got != tc.want {
			t.Errorf("ReplaceLast(%q, %q) = %q, want %q", tc.line, tc.token, got, tc.want)
		}
	}
}

func TestSpan(t *testing.T) {
	tests := []struct{ value, want string }{
		{"2023", "Jan 01 '23 → Dec 31 '23"},
		{"2023-03-14", "Mar 14 '23 → Mar 14 '23"},
		{"..2023-06", "first commit → Jun 30 '23"},
		{"6m", "Dec 15 '25 → now"},
	}
	for _, tc := range tests {
		d, err := ParseDate(tc.value, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Span(); got != tc.want {
			t.Errorf("Span(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}
