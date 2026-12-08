package text

import "testing"

func TestContainsFold(t *testing.T) {
	tests := []struct {
		s, sub string
		want   bool
	}{
		{"Fix Flaky Test", "flaky", true},
		{"Fix Flaky Test", "fix", true},
		{"Fix Flaky Test", "test", true},
		{"Fix Flaky Test", "tests", false},
		{"abc", "", true},
		{"", "a", false},
		{"Größe ändern", "ändern", true}, // non-ASCII sub falls back
		{"GRÖSSE", "grösse", true},
		{"naïve Fix", "fix", true}, // ASCII sub in a non-ASCII string
	}
	for _, tc := range tests {
		if got := ContainsFold(tc.s, tc.sub); got != tc.want {
			t.Errorf("ContainsFold(%q, %q) = %v, want %v", tc.s, tc.sub, got, tc.want)
		}
	}
}
