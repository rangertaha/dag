// SPDX-License-Identifier: MIT

package dag

// StronglyConnected returns the strongly connected components of the graph
// using Tarjan's algorithm. The package uses it for cycle detection — any
// component with more than one vertex is a cycle — but the components are
// exposed because they have wider use.
func StronglyConnected(g *Graph) [][]Vertex {
	vertices := g.Vertices()
	t := &tarjan{
		graph: g,
		index: make(map[Vertex]int, len(vertices)),
		low:   make(map[Vertex]int, len(vertices)),
	}
	for _, v := range vertices {
		if _, visited := t.index[v]; !visited {
			t.visit(v)
		}
	}
	return t.components
}

// tarjan holds the bookkeeping for Tarjan's strongly-connected-components
// algorithm.
type tarjan struct {
	graph      *Graph
	next       int
	index      map[Vertex]int
	low        map[Vertex]int
	stack      []Vertex
	onStack    map[Vertex]bool
	components [][]Vertex
}

// visit performs the recursive step of Tarjan's algorithm for v.
func (t *tarjan) visit(v Vertex) {
	if t.onStack == nil {
		t.onStack = make(map[Vertex]bool)
	}

	t.index[v] = t.next
	t.low[v] = t.next
	t.next++
	t.stack = append(t.stack, v)
	t.onStack[v] = true

	for _, succ := range t.graph.downEdgesNoCopy(v) {
		if _, visited := t.index[succ]; !visited {
			t.visit(succ)
			t.low[v] = min(t.low[v], t.low[succ])
		} else if t.onStack[succ] {
			t.low[v] = min(t.low[v], t.index[succ])
		}
	}

	// v is the root of a component: pop the component off the stack.
	if t.low[v] == t.index[v] {
		var component []Vertex
		for {
			n := len(t.stack) - 1
			w := t.stack[n]
			t.stack = t.stack[:n]
			t.onStack[w] = false
			component = append(component, w)
			if w == v {
				break
			}
		}
		t.components = append(t.components, component)
	}
}
