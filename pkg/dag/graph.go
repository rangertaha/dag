// SPDX-License-Identifier: MIT

package dag

import (
	"fmt"
	"sort"
	"strings"
)

// Vertex of the graph. Any value may be a vertex; values that do not
// implement Hashable must be comparable.
type Vertex any

// NamedVertex is an optional interface a Vertex can implement to provide a
// human-friendly name, used when rendering the graph.
type NamedVertex interface {
	Vertex
	Name() string
}

// TolerantVertex is an optional interface a Vertex can implement to tolerate
// failures in vertices it depends on. A tolerant vertex is still executed
// when a tolerated dependency fails, while the failure continues to cascade
// to vertices further up the graph.
type TolerantVertex interface {
	Vertex

	// AllowUpstreamFailure reports whether the receiver tolerates a failure
	// in the given dependency vertex.
	AllowUpstreamFailure(Vertex) bool
}

// A Grapher is any type that can present itself as a directed graph. Graph
// and AcyclicGraph return themselves.
type Grapher interface {
	DirectedGraph() Grapher
}

// Subgrapher allows a Vertex to be a graph itself, by returning a Grapher.
type Subgrapher interface {
	Subgraph() Grapher
}

// Graph is a directed graph of vertices and edges, used to represent
// dependencies: an edge from source to target means the source depends on
// the target. The zero value is an empty graph ready for use.
type Graph struct {
	vertices  Set
	edges     Set
	downEdges map[any]Set
	upEdges   map[any]Set
}

// DirectedGraph implements Grapher.
func (g *Graph) DirectedGraph() Grapher {
	return g
}

// init lazily allocates the graph's internal storage so the zero value
// works.
func (g *Graph) init() {
	if g.vertices == nil {
		g.vertices = make(Set)
	}
	if g.edges == nil {
		g.edges = make(Set)
	}
	if g.downEdges == nil {
		g.downEdges = make(map[any]Set)
	}
	if g.upEdges == nil {
		g.upEdges = make(map[any]Set)
	}
}

// Vertices returns all vertices in the graph, in no particular order.
func (g *Graph) Vertices() []Vertex {
	result := make([]Vertex, 0, len(g.vertices))
	for _, v := range g.vertices {
		result = append(result, v)
	}
	return result
}

// Edges returns all edges in the graph, in no particular order.
func (g *Graph) Edges() []Edge {
	result := make([]Edge, 0, len(g.edges))
	for _, e := range g.edges {
		result = append(result, e.(Edge))
	}
	return result
}

// EdgesFrom returns the edges whose source is v.
func (g *Graph) EdgesFrom(v Vertex) []Edge {
	var result []Edge
	source := hashcode(v)
	for _, e := range g.Edges() {
		if hashcode(e.Source()) == source {
			result = append(result, e)
		}
	}
	return result
}

// EdgesTo returns the edges whose target is v.
func (g *Graph) EdgesTo(v Vertex) []Edge {
	var result []Edge
	target := hashcode(v)
	for _, e := range g.Edges() {
		if hashcode(e.Target()) == target {
			result = append(result, e)
		}
	}
	return result
}

// HasVertex reports whether v is present in the graph.
func (g *Graph) HasVertex(v Vertex) bool {
	return g.vertices.Include(v)
}

// HasEdge reports whether e is present in the graph.
func (g *Graph) HasEdge(e Edge) bool {
	return g.edges.Include(e)
}

// Add adds a vertex to the graph. Adding the same vertex more than once is a
// no-op. The vertex is returned for convenience.
func (g *Graph) Add(v Vertex) Vertex {
	g.init()
	g.vertices.Add(v)
	return v
}

// Remove removes a vertex from the graph, along with every edge that has it
// as a source or a target.
func (g *Graph) Remove(v Vertex) Vertex {
	g.vertices.Delete(v)

	for _, target := range g.downEdgesNoCopy(v).Copy() {
		g.RemoveEdge(BasicEdge(v, target))
	}
	for _, source := range g.upEdgesNoCopy(v).Copy() {
		g.RemoveEdge(BasicEdge(source, v))
	}

	return nil
}

// Replace swaps original for replacement, reconnecting all of original's
// edges to replacement. It reports whether original was present in the
// graph; when it is not, the graph is left unchanged.
func (g *Graph) Replace(original, replacement Vertex) bool {
	if !g.vertices.Include(original) {
		return false
	}
	if original == replacement {
		return true
	}

	g.Add(replacement)
	for _, target := range g.downEdgesNoCopy(original).Copy() {
		g.Connect(BasicEdge(replacement, target))
	}
	for _, source := range g.upEdgesNoCopy(original).Copy() {
		g.Connect(BasicEdge(source, replacement))
	}
	g.Remove(original)

	return true
}

// Connect adds an edge to the graph, creating the dependency
// edge.Source() -> edge.Target(). Connecting an already-connected pair of
// vertices is a no-op.
func (g *Graph) Connect(edge Edge) {
	g.init()

	source := edge.Source()
	target := edge.Target()
	sourceCode := hashcode(source)
	targetCode := hashcode(target)

	// Only one edge may exist between a pair of vertices.
	if s, ok := g.downEdges[sourceCode]; ok && s.Include(target) {
		return
	}

	g.edges.Add(edge)

	down, ok := g.downEdges[sourceCode]
	if !ok {
		down = make(Set)
		g.downEdges[sourceCode] = down
	}
	down.Add(target)

	up, ok := g.upEdges[targetCode]
	if !ok {
		up = make(Set)
		g.upEdges[targetCode] = up
	}
	up.Add(source)
}

// RemoveEdge removes an edge from the graph, leaving its vertices in place.
func (g *Graph) RemoveEdge(edge Edge) {
	g.init()

	g.edges.Delete(edge)

	if s, ok := g.downEdges[hashcode(edge.Source())]; ok {
		s.Delete(edge.Target())
	}
	if s, ok := g.upEdges[hashcode(edge.Target())]; ok {
		s.Delete(edge.Source())
	}
}

// UpEdges returns the vertices that are sources of edges targeting v — that
// is, the vertices that depend on v. The returned set is a copy.
func (g *Graph) UpEdges(v Vertex) Set {
	return g.upEdgesNoCopy(v).Copy()
}

// DownEdges returns the vertices that are targets of edges originating at
// v — that is, the vertices v depends on. The returned set is a copy.
func (g *Graph) DownEdges(v Vertex) Set {
	return g.downEdgesNoCopy(v).Copy()
}

// downEdgesNoCopy returns the internal set of vertices v depends on. The
// caller must not modify it.
func (g *Graph) downEdgesNoCopy(v Vertex) Set {
	g.init()
	return g.downEdges[hashcode(v)]
}

// upEdgesNoCopy returns the internal set of vertices depending on v. The
// caller must not modify it.
func (g *Graph) upEdgesNoCopy(v Vertex) Set {
	g.init()
	return g.upEdges[hashcode(v)]
}

// Subsume imports every vertex and edge of other into the receiver, leaving
// other unchanged. Vertices already present are retained, and duplicate
// edges are ignored.
func (g *Graph) Subsume(other *Graph) {
	for _, v := range other.vertices {
		g.Add(v)
	}
	for _, e := range other.edges {
		g.Connect(e.(Edge))
	}
}

// sortedVertexNames returns the vertex names in sorted order along with a
// mapping back to the vertices, for deterministic rendering.
func (g *Graph) sortedVertexNames() ([]string, map[string]Vertex) {
	vertices := g.Vertices()
	names := make([]string, 0, len(vertices))
	byName := make(map[string]Vertex, len(vertices))
	for _, v := range vertices {
		name := VertexName(v)
		names = append(names, name)
		byName[name] = v
	}
	sort.Strings(names)
	return names, byName
}

// sortedDeps returns the vertices v depends on, sorted by name.
func (g *Graph) sortedDeps(v Vertex) []Vertex {
	targets := g.downEdgesNoCopy(v)
	deps := make([]Vertex, 0, targets.Len())
	for _, target := range targets {
		deps = append(deps, target)
	}
	sort.Slice(deps, func(i, j int) bool {
		return VertexName(deps[i]) < VertexName(deps[j])
	})
	return deps
}

// sortedDepNames returns the names of the vertices v depends on, sorted.
func (g *Graph) sortedDepNames(v Vertex) []string {
	deps := g.sortedDeps(v)
	names := make([]string, len(deps))
	for i, dep := range deps {
		names[i] = VertexName(dep)
	}
	return names
}

// String returns a human-friendly rendering of the graph: each vertex name
// on its own line followed by the indented names of its dependencies, all
// alphabetized for determinism.
func (g *Graph) String() string {
	var buf strings.Builder
	names, byName := g.sortedVertexNames()
	for _, name := range names {
		buf.WriteString(name + "\n")
		for _, dep := range g.sortedDepNames(byName[name]) {
			buf.WriteString("  " + dep + "\n")
		}
	}
	return buf.String()
}

// StringWithNodeTypes renders the graph like String, annotating every vertex
// with its Go type.
func (g *Graph) StringWithNodeTypes() string {
	var buf strings.Builder
	names, byName := g.sortedVertexNames()
	for _, name := range names {
		v := byName[name]
		fmt.Fprintf(&buf, "%s - %T\n", name, v)

		targets := g.downEdgesNoCopy(v)
		deps := make([]string, 0, targets.Len())
		byDep := make(map[string]Vertex, targets.Len())
		for _, target := range targets {
			dep := VertexName(target)
			deps = append(deps, dep)
			byDep[dep] = target
		}
		sort.Strings(deps)
		for _, dep := range deps {
			fmt.Fprintf(&buf, "  %s - %T\n", dep, byDep[dep])
		}
	}
	return buf.String()
}

// VertexName returns the display name of a vertex: its Name() if it is a
// NamedVertex, its String() if it is a fmt.Stringer, and its default
// formatting otherwise.
func VertexName(raw Vertex) string {
	switch v := raw.(type) {
	case NamedVertex:
		return v.Name()
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprintf("%v", raw)
	}
}
