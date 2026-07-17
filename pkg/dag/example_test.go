// SPDX-License-Identifier: MIT

package dag

import "fmt"

func ExampleAcyclicGraph_TransitiveReduction() {
	var g AcyclicGraph
	g.Add("a")
	g.Add("b")
	g.Add("c")
	g.Connect(BasicEdge("a", "b"))
	g.Connect(BasicEdge("b", "c"))
	g.Connect(BasicEdge("a", "c")) // redundant: c is reachable via b

	g.TransitiveReduction()
	fmt.Print(g.String())
	// Output:
	// a
	//   b
	// b
	//   c
	// c
}

func ExampleGraph_Mermaid() {
	var g Graph
	g.Add("app")
	g.Add("db")
	g.Connect(BasicEdge("app", "db"))
	fmt.Print(string(g.Mermaid(nil)))
	// Output:
	// flowchart TD
	// 	n0["app"]
	// 	n1["db"]
	// 	n0 --> n1
}

func ExampleAcyclicGraph_TopologicalOrder() {
	var g AcyclicGraph
	g.Add("deploy")
	g.Add("build")
	g.Connect(BasicEdge("deploy", "build"))

	for _, v := range g.ReverseTopologicalOrder() {
		fmt.Println(v)
	}
	// Output:
	// build
	// deploy
}
