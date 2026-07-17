// SPDX-License-Identifier: MIT

package dag

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestGraphAddRemove(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Add("b") // duplicate is a no-op

	if got := len(g.Vertices()); got != 2 {
		t.Fatalf("expected 2 vertices, got %d", got)
	}
	if !g.HasVertex("a") || !g.HasVertex("b") {
		t.Fatal("expected graph to contain a and b")
	}

	g.Remove("a")
	if g.HasVertex("a") {
		t.Fatal("expected a to be removed")
	}
}

func TestGraphConnect(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("a", "b")) // duplicate is a no-op

	if got := len(g.Edges()); got != 1 {
		t.Fatalf("expected 1 edge, got %d", got)
	}
	if !g.HasEdge(BasicEdge("a", "b")) {
		t.Fatal("expected edge a -> b")
	}
	if !g.DownEdges("a").Include("b") {
		t.Fatal("expected b in DownEdges(a)")
	}
	if !g.UpEdges("b").Include("a") {
		t.Fatal("expected a in UpEdges(b)")
	}
}

func TestGraphRemoveVertexRemovesEdges(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Add("c")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("b", "c"))

	g.Remove("b")

	if got := len(g.Edges()); got != 0 {
		t.Fatalf("expected all edges removed, got %d", got)
	}
	if g.DownEdges("a").Include("b") {
		t.Fatal("expected dangling down edge to be removed")
	}
	if g.UpEdges("c").Include("b") {
		t.Fatal("expected dangling up edge to be removed")
	}
}

func TestGraphRemoveEdge(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))
	g.RemoveEdge(BasicEdge("a", "b"))

	if len(g.Edges()) != 0 || g.DownEdges("a").Include("b") || g.UpEdges("b").Include("a") {
		t.Fatal("expected edge to be fully removed")
	}
	if !g.HasVertex("a") || !g.HasVertex("b") {
		t.Fatal("expected vertices to remain")
	}
}

func TestGraphReplace(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Add("c")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("b", "c"))

	if !g.Replace("b", "x") {
		t.Fatal("expected Replace to report success")
	}
	if g.HasVertex("b") {
		t.Fatal("expected b to be gone")
	}
	if !g.DownEdges("a").Include("x") {
		t.Fatal("expected a -> x")
	}
	if !g.DownEdges("x").Include("c") {
		t.Fatal("expected x -> c")
	}

	if g.Replace("missing", "y") {
		t.Fatal("expected Replace of a missing vertex to report failure")
	}
}

func TestGraphEdgesFromTo(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Add("c")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("a", "c"))
	g.Connect(BasicEdge("b", "c"))

	if got := len(g.EdgesFrom("a")); got != 2 {
		t.Fatalf("expected 2 edges from a, got %d", got)
	}
	if got := len(g.EdgesTo("c")); got != 2 {
		t.Fatalf("expected 2 edges to c, got %d", got)
	}
}

func TestGraphSubsume(t *testing.T) {
	var g, h Graph
	g.Add("a")
	h.Add("a")
	h.Add("b")
	h.Connect(BasicEdge("a", "b"))

	g.Subsume(&h)

	if got := len(g.Vertices()); got != 2 {
		t.Fatalf("expected 2 vertices, got %d", got)
	}
	if !g.HasEdge(BasicEdge("a", "b")) {
		t.Fatal("expected edge a -> b to be imported")
	}
}

func TestGraphString(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Add("c")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("a", "c"))

	expected := strings.TrimLeft(`
a
  b
  c
b
c
`, "\n")
	if got := g.String(); got != expected {
		t.Fatalf("unexpected String output:\n%s", got)
	}
}

type namedVertex struct{ name string }

func (v *namedVertex) Name() string { return v.name }

func TestVertexName(t *testing.T) {
	if got := VertexName("plain"); got != "plain" {
		t.Fatalf("expected plain, got %q", got)
	}
	if got := VertexName(&namedVertex{name: "custom"}); got != "custom" {
		t.Fatalf("expected custom, got %q", got)
	}
	if got := VertexName(42); got != "42" {
		t.Fatalf("expected 42, got %q", got)
	}
}

type hashedVertex struct {
	id   string
	data int // not part of identity
}

func (v hashedVertex) Hashcode() interface{} { return v.id }
func (v hashedVertex) Name() string          { return v.id }

func TestGraphHashable(t *testing.T) {
	var g Graph
	g.Add(hashedVertex{id: "a", data: 1})
	g.Add(hashedVertex{id: "a", data: 2}) // same identity, deduplicated

	if got := len(g.Vertices()); got != 1 {
		t.Fatalf("expected 1 vertex, got %d", got)
	}
	if !g.HasVertex(hashedVertex{id: "a", data: 99}) {
		t.Fatal("expected lookup by hashcode to succeed")
	}
}

func TestGraphDot(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))

	dot := string(g.Dot(nil))
	for _, want := range []string{"digraph {", `"a"`, `"b"`, `"a" -> "b"`} {
		if !strings.Contains(dot, want) {
			t.Fatalf("expected Dot output to contain %q:\n%s", want, dot)
		}
	}
}

func TestGraphMermaid(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))

	mermaid := string(g.Mermaid(nil))
	for _, want := range []string{"flowchart TD", `n0["a"]`, `n1["b"]`, "n0 --> n1"} {
		if !strings.Contains(mermaid, want) {
			t.Fatalf("expected Mermaid output to contain %q:\n%s", want, mermaid)
		}
	}
}

func TestGraphStringWithNodeTypes(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Add(1)
	g.Connect(BasicEdge("a", 1))

	got := g.StringWithNodeTypes()
	if !strings.Contains(got, "a - string") || !strings.Contains(got, "1 - int") {
		t.Fatalf("unexpected output:\n%s", got)
	}
}

// sortedNames converts a vertex slice to sorted names, for order-insensitive
// comparisons.
func sortedNames(vs []Vertex) []string {
	names := make([]string, len(vs))
	for i, v := range vs {
		names[i] = VertexName(v)
	}
	slices.Sort(names)
	return names
}

// setNames converts a Set to sorted names.
func setNames(s Set) []string {
	return sortedNames(AsVertexList(s))
}

func ExampleGraph_String() {
	var g Graph
	g.Add("app")
	g.Add("db")
	g.Connect(BasicEdge("app", "db"))
	fmt.Print(g.String())
	// Output:
	// app
	//   db
	// db
}
