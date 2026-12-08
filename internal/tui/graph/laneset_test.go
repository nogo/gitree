package graph

import "testing"

func TestLaneSet(t *testing.T) {
	s := newLaneSet(map[int]string{0: "a", 63: "b", 64: "c", 130: "d"}, 5)
	for _, lane := range []int{0, 5, 63, 64, 130} {
		if !s.Has(lane) {
			t.Errorf("Has(%d) = false, want true", lane)
		}
	}
	for _, lane := range []int{-1, 1, 62, 65, 129, 131, 1000} {
		if s.Has(lane) {
			t.Errorf("Has(%d) = true, want false", lane)
		}
	}
	if got := s.Max(); got != 130 {
		t.Errorf("Max() = %d, want 130", got)
	}
}

func TestLaneSet_EmptyAndNil(t *testing.T) {
	var s LaneSet
	if s.Has(0) || s.Max() != -1 {
		t.Errorf("nil set: Has(0)=%v Max()=%d, want false, -1", s.Has(0), s.Max())
	}
	if got := newLaneSet(nil, 0).Max(); got != 0 {
		t.Errorf("only own lane: Max() = %d, want 0", got)
	}
}
