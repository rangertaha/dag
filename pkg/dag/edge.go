// SPDX-License-Identifier: MIT

package dag

// Edge is a directed connection from a source vertex to a target vertex. By
// convention the source depends on the target.
type Edge interface {
	Source() Vertex
	Target() Vertex

	Hashable
}

// BasicEdge returns an Edge that connects the given source and target. Two
// basic edges between the same pair of vertices hash identically, so
// connecting the same pair twice adds only one edge.
func BasicEdge(source, target Vertex) Edge {
	return &basicEdge{S: source, T: target}
}

// basicEdge is the minimal Edge implementation: it records the source and
// target as given.
type basicEdge struct {
	S, T Vertex
}

func (e *basicEdge) Source() Vertex {
	return e.S
}

func (e *basicEdge) Target() Vertex {
	return e.T
}

func (e *basicEdge) Hashcode() interface{} {
	return [...]interface{}{e.S, e.T}
}
