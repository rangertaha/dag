// SPDX-License-Identifier: MIT

package dag

import "testing"

// benchGraph builds a layered DAG: vertex i depends on i/2, forming a
// binary tree of depth log2(n) rooted at 0... which everything descends
// from, so vertex 0 executes first in a walk.
func benchGraph(n int) *AcyclicGraph {
	var g AcyclicGraph
	for i := range n {
		g.Add(i)
	}
	for i := 1; i < n; i++ {
		g.Connect(BasicEdge(i, i/2))
	}
	return &g
}

func BenchmarkWalk1000(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		g := benchGraph(1000)
		b.StartTimer()
		if err := g.Walk(func(Vertex) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkTopologicalOrder1000(b *testing.B) {
	g := benchGraph(1000)
	b.ReportAllocs()
	for b.Loop() {
		g.TopologicalOrder()
	}
}

func BenchmarkStronglyConnected1000(b *testing.B) {
	g := benchGraph(1000)
	b.ReportAllocs()
	for b.Loop() {
		StronglyConnected(&g.Graph)
	}
}

func BenchmarkConnect(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		var g Graph
		for i := range 1000 {
			g.Add(i)
		}
		b.StartTimer()
		for i := 1; i < 1000; i++ {
			g.Connect(BasicEdge(i, i/2))
		}
	}
}
