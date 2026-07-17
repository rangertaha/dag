// SPDX-License-Identifier: MIT

package dag

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// AcyclicGraph is a specialization of Graph that is expected to be free of
// cycles: a DAG.
type AcyclicGraph struct {
	Graph
}

// WalkFunc is the callback invoked for each vertex during a walk. A non-nil
// error marks the vertex as failed, which skips every vertex that depends on
// it (unless that vertex tolerates the failure via TolerantVertex).
type WalkFunc func(Vertex) error

// DepthWalkFunc is the callback for depth-aware traversals; it receives the
// vertex and its depth from the starting set.
type DepthWalkFunc func(Vertex, int) error

// DirectedGraph implements Grapher.
func (g *AcyclicGraph) DirectedGraph() Grapher {
	return g
}

// walkMode selects the direction and discipline of a traversal.
type walkMode uint8

const (
	depthFirst walkMode = 1 << iota
	breadthFirst
	downOrder
	upOrder
)

var (
	// errStopWalkBranch halts the descent of the current branch of a
	// traversal; the walk continues with vertices already queued.
	errStopWalkBranch = errors.New("stop walk branch")

	// errStopWalk halts the entire traversal.
	errStopWalk = errors.New("stop walk")
)

// Ancestors returns every vertex reachable by walking down (through
// dependencies) from the given vertices, not including the vertices
// themselves.
func (g *AcyclicGraph) Ancestors(vs ...Vertex) Set {
	start := make(Set)
	for _, v := range vs {
		for _, dep := range g.downEdgesNoCopy(v) {
			start.Add(dep)
		}
	}

	result := make(Set)
	// The callback never fails, so neither can the walk.
	_ = g.DepthFirstWalk(start, func(v Vertex, _ int) error {
		result.Add(v)
		return nil
	})
	return result
}

// Descendants returns every vertex reachable by walking up (through
// dependents) from v, not including v itself.
func (g *AcyclicGraph) Descendants(v Vertex) Set {
	start := make(Set)
	for _, dependent := range g.upEdgesNoCopy(v) {
		start.Add(dependent)
	}

	result := make(Set)
	// The callback never fails, so neither can the walk.
	_ = g.ReverseDepthFirstWalk(start, func(v Vertex, _ int) error {
		result.Add(v)
		return nil
	})
	return result
}

// FirstAncestorsWith walks down from v and returns the first vertex on each
// branch for which match returns true, without descending past a match.
func (g *AcyclicGraph) FirstAncestorsWith(v Vertex, match func(Vertex) bool) Set {
	start := make(Set)
	for _, dep := range g.downEdgesNoCopy(v) {
		start.Add(dep)
	}

	result := make(Set)
	_ = g.DepthFirstWalk(start, func(v Vertex, _ int) error {
		if match(v) {
			result.Add(v)
			return errStopWalkBranch
		}
		return nil
	})
	return result
}

// FirstDescendantsWith walks up from v and returns the first vertex on each
// branch for which match returns true, without ascending past a match.
func (g *AcyclicGraph) FirstDescendantsWith(v Vertex, match func(Vertex) bool) Set {
	start := make(Set)
	for _, dependent := range g.upEdgesNoCopy(v) {
		start.Add(dependent)
	}

	result := make(Set)
	_ = g.ReverseDepthFirstWalk(start, func(v Vertex, _ int) error {
		if match(v) {
			result.Add(v)
			return errStopWalkBranch
		}
		return nil
	})
	return result
}

// MatchAncestor reports whether match returns true for any vertex v depends
// on, directly or transitively.
func (g *AcyclicGraph) MatchAncestor(v Vertex, match func(Vertex) bool) bool {
	start := make(Set)
	for _, dep := range g.downEdgesNoCopy(v) {
		start.Add(dep)
	}

	found := false
	_ = g.DepthFirstWalk(start, func(v Vertex, _ int) error {
		if match(v) {
			found = true
			return errStopWalk
		}
		return nil
	})
	return found
}

// MatchDescendant reports whether match returns true for any vertex that
// depends on v, directly or transitively.
func (g *AcyclicGraph) MatchDescendant(v Vertex, match func(Vertex) bool) bool {
	start := make(Set)
	for _, dependent := range g.upEdgesNoCopy(v) {
		start.Add(dependent)
	}

	found := false
	_ = g.ReverseDepthFirstWalk(start, func(v Vertex, _ int) error {
		if match(v) {
			found = true
			return errStopWalk
		}
		return nil
	})
	return found
}

// Root returns the single vertex that nothing else depends on, or an error
// if the graph has no root or more than one.
//
// Complexity: O(V).
func (g *AcyclicGraph) Root() (Vertex, error) {
	var roots []Vertex
	for _, v := range g.Vertices() {
		if g.upEdgesNoCopy(v).Len() == 0 {
			roots = append(roots, v)
		}
	}

	switch len(roots) {
	case 1:
		return roots[0], nil
	case 0:
		return nil, fmt.Errorf("no roots found")
	default:
		names := make([]string, len(roots))
		for i, root := range roots {
			names[i] = VertexName(root)
		}
		slices.Sort(names)
		return nil, fmt.Errorf("multiple roots: %s", strings.Join(names, ", "))
	}
}

// TransitiveReduction mutates the graph in place into its transitive
// reduction: the graph with as few edges as possible while preserving
// reachability. Given A -> B, A -> C, and B -> C, the edge A -> C is
// removed because C stays reachable from A through B.
//
// The graph must be free of cycles for the result to be meaningful.
//
// Complexity: O(V(V+E)).
func (g *AcyclicGraph) TransitiveReduction() {
	// For each vertex u, walk down from u's direct dependencies. Every
	// vertex reachable below a direct dependency that is itself also a
	// direct dependency of u is redundant, so drop u's direct edge to it.
	for _, u := range g.Vertices() {
		uTargets := g.downEdgesNoCopy(u)

		_ = g.DepthFirstWalk(g.downEdgesNoCopy(u), func(v Vertex, _ int) error {
			for _, shared := range uTargets.Intersection(g.downEdgesNoCopy(v)) {
				g.RemoveEdge(BasicEdge(u, shared))
			}
			return nil
		})
	}
}

// Validate checks that the graph is a valid DAG: a single root, no cycles,
// and no self-referencing vertices. All problems found are joined into the
// returned error.
func (g *AcyclicGraph) Validate() error {
	if _, err := g.Root(); err != nil {
		return err
	}
	return g.validateCycles()
}

// validateCycles reports every cycle and self-reference in the graph,
// joined into one error.
func (g *AcyclicGraph) validateCycles() error {
	var err error
	for _, cycle := range g.Cycles() {
		names := make([]string, len(cycle))
		for i, v := range cycle {
			names[i] = VertexName(v)
		}

		// Tarjan yields the component in reverse traversal order; flip it
		// so the cycle reads in dependency direction, then rotate it so the
		// same cycle always renders the same way.
		slices.Reverse(names)
		names = rotateSmallestFirst(names)

		err = errors.Join(err, fmt.Errorf("cycle:\n  %s", strings.Join(names, "\n  ")))
	}

	for _, e := range g.Edges() {
		if e.Source() == e.Target() {
			err = errors.Join(err, fmt.Errorf("self reference: %s", VertexName(e.Source())))
		}
	}

	return err
}

// rotateSmallestFirst rotates a cycle's names so the shortest (then
// lexically smallest) name comes first, giving every rendering of the same
// cycle an identical starting point.
func rotateSmallestFirst(names []string) []string {
	first := 0
	for i := 1; i < len(names); i++ {
		shorter := len(names[i]) < len(names[first])
		tie := len(names[i]) == len(names[first]) && names[i] < names[first]
		if shorter || tie {
			first = i
		}
	}
	return append(names[first:], names[:first]...)
}

// Cycles returns the cycles between the graph's vertices. Self-referencing
// vertices are not reported and must be detected separately.
func (g *AcyclicGraph) Cycles() [][]Vertex {
	var cycles [][]Vertex
	for _, component := range StronglyConnected(&g.Graph) {
		if len(component) > 1 {
			cycles = append(cycles, component)
		}
	}
	return cycles
}

// Walk visits every vertex of the graph in parallel where possible, in
// dependency order: a vertex runs only after everything it depends on has
// completed. Errors from all callbacks are joined into the returned error.
//
// If the graph contains a cycle or a self-referencing vertex — which could
// never finish walking — Walk runs nothing and returns the validation
// error.
func (g *AcyclicGraph) Walk(cb WalkFunc) error {
	// A cycle would deadlock the walk: every vertex on it waits for
	// another. Refuse it up front.
	if err := g.validateCycles(); err != nil {
		return err
	}

	w := &Walker{Callback: cb, Reverse: true}
	w.Update(g)
	return w.Wait()
}

// WalkContext is like Walk but stops once ctx is done: no callback starts
// after the context ends. Callbacks already running are not interrupted —
// respect ctx inside the callback for prompt cancellation. When the context
// ends the walk early, its error is joined into the returned error.
func (g *AcyclicGraph) WalkContext(ctx context.Context, cb WalkFunc) error {
	if err := g.validateCycles(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	w := &Walker{
		Reverse: true,
		Callback: func(v Vertex) error {
			// Once ctx ends, skip the vertex: this is the guarantee that no
			// callback starts after cancellation. The context error itself
			// is reported once, below.
			if ctx.Err() != nil {
				return nil
			}
			return cb(v)
		},
	}
	w.Update(g)

	err := w.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = errors.Join(err, ctxErr)
	}
	return err
}

// TopologicalOrder returns a topological sort of the graph: every edge's
// source vertex is ordered before its target. Any valid order may be
// returned. It panics if the graph contains a cycle.
func (g *AcyclicGraph) TopologicalOrder() []Vertex {
	return g.topoOrder(upOrder)
}

// ReverseTopologicalOrder returns a topological sort of the graph: every
// edge's target vertex is ordered before its source. Any valid order may be
// returned. It panics if the graph contains a cycle.
func (g *AcyclicGraph) ReverseTopologicalOrder() []Vertex {
	return g.topoOrder(downOrder)
}

// topoOrder is a DFS-based topological sort over the direction selected by
// mode.
func (g *AcyclicGraph) topoOrder(mode walkMode) []Vertex {
	sorted := make([]Vertex, 0, len(g.vertices))
	active := make(map[Vertex]bool) // vertices on the current DFS path
	done := make(map[Vertex]bool)

	var visit func(v Vertex)
	visit = func(v Vertex) {
		if done[v] {
			return
		}
		if active[v] {
			panic("cycle found in dag")
		}

		active[v] = true
		var next Set
		if mode&downOrder != 0 {
			next = g.downEdgesNoCopy(v)
		} else {
			next = g.upEdgesNoCopy(v)
		}
		for _, u := range next {
			visit(u)
		}
		active[v] = false

		done[v] = true
		sorted = append(sorted, v)
	}

	for _, v := range g.Vertices() {
		visit(v)
	}

	return sorted
}

// DepthFirstWalk walks the graph depth-first down (through dependencies)
// from the vertices in start.
func (g *AcyclicGraph) DepthFirstWalk(start Set, f DepthWalkFunc) error {
	return g.walk(depthFirst|downOrder, false, start, f)
}

// ReverseDepthFirstWalk walks the graph depth-first up (through dependents)
// from the vertices in start.
func (g *AcyclicGraph) ReverseDepthFirstWalk(start Set, f DepthWalkFunc) error {
	return g.walk(depthFirst|upOrder, false, start, f)
}

// BreadthFirstWalk walks the graph breadth-first down (through
// dependencies) from the vertices in start.
func (g *AcyclicGraph) BreadthFirstWalk(start Set, f DepthWalkFunc) error {
	return g.walk(breadthFirst|downOrder, false, start, f)
}

// ReverseBreadthFirstWalk walks the graph breadth-first up (through
// dependents) from the vertices in start.
func (g *AcyclicGraph) ReverseBreadthFirstWalk(start Set, f DepthWalkFunc) error {
	return g.walk(breadthFirst|upOrder, false, start, f)
}

// vertexAtDepth pairs a vertex with its depth from the walk's starting set.
type vertexAtDepth struct {
	Vertex Vertex
	Depth  int
}

// walk traverses the graph from start in the direction and discipline
// selected by mode, visiting each vertex at most once. With sorted set,
// vertices are expanded in name order for deterministic traversal (used by
// tests).
func (g *AcyclicGraph) walk(mode walkMode, sorted bool, start Set, f DepthWalkFunc) error {
	frontier := appendFrontier(nil, start, 0, sorted)
	visited := make(map[Vertex]struct{})

	for len(frontier) > 0 {
		var current vertexAtDepth
		if mode&depthFirst != 0 {
			// Depth-first: the frontier is a stack.
			current = frontier[len(frontier)-1]
			frontier = frontier[:len(frontier)-1]
		} else {
			// Breadth-first: the frontier is a queue.
			current = frontier[0]
			frontier = frontier[1:]
		}

		if _, ok := visited[current.Vertex]; ok {
			continue
		}
		visited[current.Vertex] = struct{}{}

		switch err := f(current.Vertex, current.Depth); err {
		case nil:
		case errStopWalk:
			return nil
		case errStopWalkBranch:
			continue
		default:
			return err
		}

		var next Set
		if mode&downOrder != 0 {
			next = g.downEdgesNoCopy(current.Vertex)
		} else {
			next = g.upEdgesNoCopy(current.Vertex)
		}
		frontier = appendFrontier(frontier, next, current.Depth+1, sorted)
	}
	return nil
}

// appendFrontier appends the vertices of next to the frontier at the given
// depth, optionally sorting the appended vertices by name.
func appendFrontier(frontier []vertexAtDepth, next Set, depth int, sorted bool) []vertexAtDepth {
	mark := len(frontier)
	for _, v := range next {
		frontier = append(frontier, vertexAtDepth{Vertex: v, Depth: depth})
	}
	if sorted {
		slices.SortFunc(frontier[mark:], func(a, b vertexAtDepth) int {
			return strings.Compare(VertexName(a.Vertex), VertexName(b.Vertex))
		})
	}
	return frontier
}

// AsVertexList converts a Set to a []Vertex.
func AsVertexList(s Set) []Vertex {
	result := make([]Vertex, 0, len(s))
	for _, v := range s {
		result = append(result, v)
	}
	return result
}
