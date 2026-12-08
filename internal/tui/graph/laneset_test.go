package graph

import "testing"

func TestLaneSet(t *testing.T) {
	var running LaneSet
	for _, lane := range []int{0, 63, 64, 130} {
		running.add(lane)
	}
	s := running.with(5)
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
	if running.Has(5) {
		t.Error("with changed the receiver")
	}
}

func TestLaneSet_RemoveAndTrim(t *testing.T) {
	var running LaneSet
	running.add(200)
	running.add(3)
	running.remove(200)
	running.remove(999) // beyond the set: no-op
	s := running.with(1)
	if len(s) != 1 {
		t.Errorf("snapshot keeps %d words, want 1 (trailing zero words trimmed)", len(s))
	}
	if s.Max() != 3 || s.Has(200) {
		t.Errorf("after remove: Max()=%d Has(200)=%v, want 3, false", s.Max(), s.Has(200))
	}
}

func TestLaneSet_EmptyAndNil(t *testing.T) {
	var s LaneSet
	if s.Has(0) || s.Max() != -1 {
		t.Errorf("nil set: Has(0)=%v Max()=%d, want false, -1", s.Has(0), s.Max())
	}
	if got := s.with(0).Max(); got != 0 {
		t.Errorf("only own lane: Max() = %d, want 0", got)
	}
}
