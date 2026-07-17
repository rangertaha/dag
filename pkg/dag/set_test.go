// SPDX-License-Identifier: MIT

package dag

import (
	"slices"
	"testing"
)

func makeSet(items ...string) Set {
	s := make(Set)
	for _, item := range items {
		s.Add(item)
	}
	return s
}

func TestSetAddDeleteInclude(t *testing.T) {
	s := makeSet("a", "b")
	if !s.Include("a") || !s.Include("b") || s.Include("c") {
		t.Fatal("unexpected membership")
	}

	s.Delete("a")
	if s.Include("a") || s.Len() != 1 {
		t.Fatal("expected a to be deleted")
	}
}

func TestSetIntersection(t *testing.T) {
	got := setNames(makeSet("a", "b", "c").Intersection(makeSet("b", "c", "d")))
	if !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("expected [b c], got %v", got)
	}

	if makeSet("a").Intersection(nil).Len() != 0 {
		t.Fatal("expected empty intersection with nil set")
	}
}

func TestSetDifference(t *testing.T) {
	got := setNames(makeSet("a", "b", "c").Difference(makeSet("b")))
	if !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("expected [a c], got %v", got)
	}

	got = setNames(makeSet("a").Difference(nil))
	if !slices.Equal(got, []string{"a"}) {
		t.Fatalf("expected [a], got %v", got)
	}
}

func TestSetFilter(t *testing.T) {
	got := setNames(makeSet("a", "bb", "ccc").Filter(func(v interface{}) bool {
		return len(v.(string)) > 1
	}))
	if !slices.Equal(got, []string{"bb", "ccc"}) {
		t.Fatalf("expected [bb ccc], got %v", got)
	}
}

func TestSetCopy(t *testing.T) {
	s := makeSet("a")
	c := s.Copy()
	c.Add("b")

	if s.Len() != 1 || c.Len() != 2 {
		t.Fatal("expected copy to be independent")
	}
}

func TestSetList(t *testing.T) {
	var got []string
	for v := range makeSet("a", "b").List() {
		got = append(got, v.(string))
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("expected [a b], got %v", got)
	}
}
