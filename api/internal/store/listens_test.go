package store

import (
	"reflect"
	"testing"
)

func TestJoinSpans(t *testing.T) {
	cases := []struct {
		in, want []Span
	}{
		{nil, []Span{}},
		{[]Span{{3, 5}, {0, 2}}, []Span{{0, 2}, {3, 5}}},
		{[]Span{{0, 2}, {1.9, 4}}, []Span{{0, 4}}},
		{[]Span{{0, 2}, {2.1, 4}}, []Span{{0, 4}}}, // a tiny gap is joined
		{[]Span{{-1, 1}, {5, 4}}, []Span{{0, 1}}},  // backwards and below 0 dropped / clamped
		{[]Span{{1.04, 2.06}}, []Span{{1, 2.1}}},
	}
	for _, c := range cases {
		if got := JoinSpans(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("JoinSpans(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestJoinSpansCapped(t *testing.T) {
	var in []Span
	for i := 0; i < 100; i++ {
		in = append(in, Span{float64(i * 2), float64(i*2) + 1})
	}
	got := JoinSpans(in)
	if len(got) != MaxSpans || got[0][0] != 0 || got[len(got)-1][1] != 199 {
		t.Fatalf("got %d spans %v…%v", len(got), got[0], got[len(got)-1])
	}
}
