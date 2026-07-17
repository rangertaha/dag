// SPDX-License-Identifier: MIT

package dag

import (
	"slices"
	"strings"
	"testing"
)

// testGraph builds an AcyclicGraph from edge pairs, adding vertices as
// needed.
func testGraph(edges ...[2]string) *AcyclicGraph {
	var g AcyclicGraph
	for _, e := range edges {
		g.Add(e[0])
		g.Add(e[1])
		g.Connect(BasicEdge(e[0], e[1]))
	}
	return &g
}

func TestAcyclicGraphRoot(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"a", "c"})
	root, err := g.Root()
	if err != nil {
		t.Fatal(err)
	}
	if root != "a" {
		t.Fatalf("expected root a, got %v", root)
	}
}

func TestAcyclicGraphRootMultiple(t *testing.T) {
	g := testGraph([2]string{"a", "c"}, [2]string{"b", "c"})
	if _, err := g.Root(); err == nil {
		t.Fatal("expected an error for multiple roots")
	}
}

func TestAcyclicGraphRootNone(t *testing.T) {
	var g AcyclicGraph
	if _, err := g.Root(); err == nil {
		t.Fatal("expected an error for an empty graph")
	}
}

func TestAcyclicGraphValidate(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "c"})
	if err := g.Validate(); err != nil {
		t.Fatalf("expected valid graph, got %v", err)
	}
}

func TestAcyclicGraphValidateCycle(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "c"}, [2]string{"c", "b"})
	err := g.Validate()
	if err == nil {
		t.Fatal("expected a cycle error")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("expected cycle in error, got %v", err)
	}
}

func TestAcyclicGraphValidateSelfRef(t *testing.T) {
	var g AcyclicGraph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("b", "b"))

	err := g.Validate()
	if err == nil || !strings.Contains(err.Error(), "self reference") {
		t.Fatalf("expected self reference error, got %v", err)
	}
}

func TestAcyclicGraphCycles(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "a"},
	)
	cycles := g.Cycles()
	if len(cycles) != 1 {
		t.Fatalf("expected 1 cycle, got %d", len(cycles))
	}
	if got := sortedNames(cycles[0]); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("unexpected cycle members: %v", got)
	}
}

func TestAcyclicGraphAncestors(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "d"},
	)
	got := setNames(g.Ancestors("b"))
	if !slices.Equal(got, []string{"c", "d"}) {
		t.Fatalf("expected [c d], got %v", got)
	}
}

func TestAcyclicGraphDescendants(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "d"},
	)
	got := setNames(g.Descendants("c"))
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("expected [a b], got %v", got)
	}
}

func TestAcyclicGraphFirstAncestorsWith(t *testing.T) {
	// a -> b -> c -> d, with c and d matching. Only c should be returned:
	// the search stops at the first match on the branch.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "d"},
	)
	match := func(v Vertex) bool { return v == "c" || v == "d" }
	got := setNames(g.FirstAncestorsWith("a", match))
	if !slices.Equal(got, []string{"c"}) {
		t.Fatalf("expected [c], got %v", got)
	}
}

func TestAcyclicGraphFirstDescendantsWith(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "d"},
	)
	match := func(v Vertex) bool { return v == "a" || v == "b" }
	got := setNames(g.FirstDescendantsWith("d", match))
	if !slices.Equal(got, []string{"b"}) {
		t.Fatalf("expected [b], got %v", got)
	}
}

func TestAcyclicGraphMatchAncestor(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "c"})
	if !g.MatchAncestor("a", func(v Vertex) bool { return v == "c" }) {
		t.Fatal("expected c to be an ancestor of a")
	}
	if g.MatchAncestor("c", func(v Vertex) bool { return v == "a" }) {
		t.Fatal("did not expect a to be an ancestor of c")
	}
}

func TestAcyclicGraphMatchDescendant(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "c"})
	if !g.MatchDescendant("c", func(v Vertex) bool { return v == "a" }) {
		t.Fatal("expected a to be a descendant of c")
	}
	if g.MatchDescendant("a", func(v Vertex) bool { return v == "c" }) {
		t.Fatal("did not expect c to be a descendant of a")
	}
}

func TestAcyclicGraphTransitiveReduction(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"a", "c"},
		[2]string{"b", "c"},
	)
	g.TransitiveReduction()

	expected := strings.TrimLeft(`
a
  b
b
  c
c
`, "\n")
	if got := g.String(); got != expected {
		t.Fatalf("unexpected graph after reduction:\n%s", got)
	}
}

func TestAcyclicGraphTopologicalOrder(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"a", "c"},
		[2]string{"b", "d"},
		[2]string{"c", "d"},
	)

	order := g.TopologicalOrder()
	assertTopological(t, g, order, false)

	reverse := g.ReverseTopologicalOrder()
	assertTopological(t, g, reverse, true)
}

// assertTopological checks that order contains every vertex exactly once
// and respects every edge: source before target (or after, when reversed).
func assertTopological(t *testing.T, g *AcyclicGraph, order []Vertex, reversed bool) {
	t.Helper()

	if len(order) != len(g.Vertices()) {
		t.Fatalf("expected %d vertices in order, got %d", len(g.Vertices()), len(order))
	}
	pos := make(map[Vertex]int, len(order))
	for i, v := range order {
		pos[v] = i
	}
	for _, e := range g.Edges() {
		src, tgt := pos[e.Source()], pos[e.Target()]
		if reversed && src < tgt {
			t.Fatalf("edge %v -> %v out of order in reverse sort", e.Source(), e.Target())
		}
		if !reversed && src > tgt {
			t.Fatalf("edge %v -> %v out of order in sort", e.Source(), e.Target())
		}
	}
}

func TestAcyclicGraphTopologicalOrderCyclePanics(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "a"})
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on cycle")
		}
	}()
	g.TopologicalOrder()
}

func TestAcyclicGraphDepthFirstWalk(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
	)

	var visited []string
	depths := map[string]int{}
	start := make(Set)
	start.Add("a")
	err := g.DepthFirstWalk(start, func(v Vertex, d int) error {
		visited = append(visited, v.(string))
		depths[v.(string)] = d
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(visited, []string{"a", "b", "c"}) {
		t.Fatalf("unexpected visit order: %v", visited)
	}
	if depths["a"] != 0 || depths["b"] != 1 || depths["c"] != 2 {
		t.Fatalf("unexpected depths: %v", depths)
	}
}

func TestAcyclicGraphReverseDepthFirstWalk(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
	)

	var visited []string
	start := make(Set)
	start.Add("c")
	err := g.ReverseDepthFirstWalk(start, func(v Vertex, _ int) error {
		visited = append(visited, v.(string))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(visited, []string{"c", "b", "a"}) {
		t.Fatalf("unexpected visit order: %v", visited)
	}
}

func TestAcyclicGraphBreadthFirstWalk(t *testing.T) {
	// a depends on b and c; both depend on d. BFS from a must visit d last.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"a", "c"},
		[2]string{"b", "d"},
		[2]string{"c", "d"},
	)

	var visited []string
	start := make(Set)
	start.Add("a")
	err := g.BreadthFirstWalk(start, func(v Vertex, _ int) error {
		visited = append(visited, v.(string))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if visited[0] != "a" || visited[len(visited)-1] != "d" || len(visited) != 4 {
		t.Fatalf("unexpected visit order: %v", visited)
	}
}

func TestStronglyConnected(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "a"},
		[2]string{"b", "c"},
	)
	components := StronglyConnected(&g.Graph)

	var sizes []int
	for _, c := range components {
		sizes = append(sizes, len(c))
	}
	slices.Sort(sizes)
	if !slices.Equal(sizes, []int{1, 2}) {
		t.Fatalf("unexpected component sizes: %v", sizes)
	}
}
