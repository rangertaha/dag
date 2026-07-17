// SPDX-License-Identifier: MIT

package dag

import (
	"bytes"
	"fmt"
)

// DotOpts configures graph rendering with Dot and Mermaid. A nil *DotOpts
// is always valid.
type DotOpts struct {
	// Verbose exists for API compatibility with the Terraform dag package
	// and is currently unused.
	Verbose bool

	// DrawCycles highlights edges that participate in a cycle (including
	// self-references) in red.
	DrawCycles bool

	// MaxDepth exists for API compatibility with the Terraform dag package
	// and is currently unused.
	MaxDepth int
}

// cycleEdges returns the set of edges that participate in a cycle, keyed by
// the hashcodes of their source and target. An edge is part of a cycle when
// it is a self-reference or when both of its ends are in the same strongly
// connected component.
func (g *Graph) cycleEdges() map[[2]any]bool {
	component := make(map[any]int)
	for i, scc := range StronglyConnected(g) {
		if len(scc) > 1 {
			for _, v := range scc {
				component[hashcode(v)] = i + 1
			}
		}
	}

	result := make(map[[2]any]bool)
	for _, e := range g.Edges() {
		source, target := hashcode(e.Source()), hashcode(e.Target())
		if source == target || (component[source] != 0 && component[source] == component[target]) {
			result[[2]any{source, target}] = true
		}
	}
	return result
}

// Dot returns a Graphviz DOT representation of the graph. Output is
// deterministic: vertices and edges are sorted by name.
func (g *Graph) Dot(opts *DotOpts) []byte {
	var cycles map[[2]any]bool
	if opts != nil && opts.DrawCycles {
		cycles = g.cycleEdges()
	}

	var buf bytes.Buffer
	buf.WriteString("digraph {\n")

	names, byName := g.sortedVertexNames()
	for _, name := range names {
		fmt.Fprintf(&buf, "\t%q\n", name)
	}
	for _, name := range names {
		v := byName[name]
		for _, dep := range g.sortedDeps(v) {
			if cycles[[2]any{hashcode(v), hashcode(dep)}] {
				fmt.Fprintf(&buf, "\t%q -> %q [color = \"red\"]\n", name, VertexName(dep))
			} else {
				fmt.Fprintf(&buf, "\t%q -> %q\n", name, VertexName(dep))
			}
		}
	}

	buf.WriteString("}\n")
	return buf.Bytes()
}

// Mermaid returns a Mermaid flowchart representation of the graph, suitable
// for embedding in Markdown. Output is deterministic: vertices and edges
// are sorted by name.
func (g *Graph) Mermaid(opts *DotOpts) []byte {
	var cycles map[[2]any]bool
	if opts != nil && opts.DrawCycles {
		cycles = g.cycleEdges()
	}

	var buf bytes.Buffer
	buf.WriteString("flowchart TD\n")

	names, byName := g.sortedVertexNames()
	ids := make(map[string]string, len(names))
	for i, name := range names {
		id := fmt.Sprintf("n%d", i)
		ids[name] = id
		fmt.Fprintf(&buf, "\t%s[%q]\n", id, name)
	}

	var cycleLinks []int
	link := 0
	for _, name := range names {
		v := byName[name]
		for _, dep := range g.sortedDeps(v) {
			fmt.Fprintf(&buf, "\t%s --> %s\n", ids[name], ids[VertexName(dep)])
			if cycles[[2]any{hashcode(v), hashcode(dep)}] {
				cycleLinks = append(cycleLinks, link)
			}
			link++
		}
	}
	for _, i := range cycleLinks {
		fmt.Fprintf(&buf, "\tlinkStyle %d stroke:red\n", i)
	}

	return buf.Bytes()
}
