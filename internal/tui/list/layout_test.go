package list

import "testing"

func TestNewRowLayoutWithGraph(t *testing.T) {
	tests := []struct {
		name                          string
		termWidth, graphWidth         int
		wantAuthor, wantHash, wantMsg int
	}{
		// 2+4+1+2+12+2+10+2+7 = 42 fixed
		{"wide keeps every column", 120, 4, ColAuthor, ColHash, 120 - 42},
		// 2+4+1+2+8+2+10 = 29 fixed: hash and its separator gone, author shrunk
		{"narrow drops hash, shrinks author", 80, 4, ColAuthorNarrow, 0, 80 - 29},
		{"message never below its minimum", 30, 40, ColAuthorNarrow, 0, minMessageWidth},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := NewRowLayoutWithGraph(tc.termWidth, tc.graphWidth)
			if l.Author != tc.wantAuthor || l.Hash != tc.wantHash || l.Message != tc.wantMsg {
				t.Errorf("got author=%d hash=%d message=%d, want %d %d %d",
					l.Author, l.Hash, l.Message, tc.wantAuthor, tc.wantHash, tc.wantMsg)
			}
			if tc.termWidth >= l.fixedWidth()+minMessageWidth && l.TotalWidth() != tc.termWidth {
				t.Errorf("TotalWidth() = %d, want %d", l.TotalWidth(), tc.termWidth)
			}
		})
	}
}
