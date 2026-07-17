// SPDX-License-Identifier: MIT

package dag

import (
	"bytes"
	"fmt"
)

// DotOpts configures graph rendering. It exists for API compatibility with
// the Terraform dag package; the options are currently ignored and a nil
// *DotOpts is always valid.
type DotOpts struct {
	// Verbose requests annotations for graph transformations. Unused.
	Verbose bool
	// DrawCycles requests that cycle edges be highlighted. Unused.
	DrawCycles bool
	// MaxDepth limits the depth of rendered subgraphs. Unused.
	MaxDepth int
}

// Dot returns a Graphviz DOT representation of the graph. Output is
// deterministic: vertices and edges are sorted by name.
func (g *Graph) Dot(_ *DotOpts) []byte {
	var buf bytes.Buffer
	buf.WriteString("digraph {\n")

	names, byName := g.sortedVertexNames()
	for _, name := range names {
		fmt.Fprintf(&buf, "\t%q\n", name)
	}
	for _, name := range names {
		for _, dep := range g.sortedDepNames(byName[name]) {
			fmt.Fprintf(&buf, "\t%q -> %q\n", name, dep)
		}
	}

	buf.WriteString("}\n")
	return buf.Bytes()
}

// Mermaid returns a Mermaid flowchart representation of the graph, suitable
// for embedding in Markdown. Output is deterministic: vertices and edges
// are sorted by name.
func (g *Graph) Mermaid(_ *DotOpts) []byte {
	var buf bytes.Buffer
	buf.WriteString("flowchart TD\n")

	names, byName := g.sortedVertexNames()
	ids := make(map[string]string, len(names))
	for i, name := range names {
		id := fmt.Sprintf("n%d", i)
		ids[name] = id
		fmt.Fprintf(&buf, "\t%s[%q]\n", id, name)
	}
	for _, name := range names {
		for _, dep := range g.sortedDepNames(byName[name]) {
			fmt.Fprintf(&buf, "\t%s --> %s\n", ids[name], ids[dep])
		}
	}

	return buf.Bytes()
}
