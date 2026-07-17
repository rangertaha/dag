# Getting started

This guide walks through building a graph, validating it, and executing it
in dependency order.

## Install

```sh
go get github.com/Rangertaha/dag
```

```go
import "github.com/Rangertaha/dag/pkg/dag"
```

## Build a graph

A `dag.AcyclicGraph` starts empty and ready to use — the zero value needs no
constructor. Add vertices, then connect them with edges. An edge points from
**source** to **target**, and the source *depends on* the target:

```go
var g dag.AcyclicGraph

g.Add("fetch")
g.Add("build")
g.Add("test")
g.Add("lint")
g.Add("deploy")

g.Connect(dag.BasicEdge("build", "fetch"))  // build depends on fetch
g.Connect(dag.BasicEdge("test", "build"))   // test depends on build
g.Connect(dag.BasicEdge("lint", "build"))   // lint depends on build
g.Connect(dag.BasicEdge("deploy", "test"))  // deploy depends on test
g.Connect(dag.BasicEdge("deploy", "lint"))  // deploy depends on lint
```

That code produces this dependency graph:

```mermaid
flowchart TD
    deploy --> test1[test]
    deploy --> lint
    test1 --> build
    lint --> build
    build --> fetch
```

Vertices can be any Go value — strings, ints, or your own structs. See
[Concepts](concepts.md) for how vertex identity works.

## Validate it

`Validate` checks that the graph is a proper DAG: exactly one root (a vertex
nothing depends on), no cycles, and no self-references. All problems are
joined into the returned error:

```go
if err := g.Validate(); err != nil {
    log.Fatal(err)
}
```

## Walk it

`Walk` executes a callback for every vertex, in parallel where possible. A
vertex runs only after everything it depends on has completed:

```go
err := g.Walk(func(v dag.Vertex) error {
    fmt.Println("running:", v)
    return nil
})
```

For the graph above the execution order is:

```mermaid
flowchart LR
    subgraph s1[stage 1]
        fetch
    end
    subgraph s2[stage 2]
        build
    end
    subgraph s3[stage 3 — concurrent]
        test1[test]
        lint
    end
    subgraph s4[stage 4]
        deploy
    end
    s1 --> s2 --> s3 --> s4
```

`test` and `lint` run **at the same time** because neither depends on the
other. If any callback returns an error, every vertex that depends on it is
skipped and `Walk` returns the joined errors. The details are covered in
[Walking & execution](walking.md).

## Inspect and render

```go
fmt.Println(g.String())             // plain-text adjacency listing
fmt.Println(string(g.Dot(nil)))     // Graphviz DOT
fmt.Println(string(g.Mermaid(nil))) // Mermaid flowchart
```

`Mermaid` output can be pasted straight into a Markdown code fence and
renders on GitHub:

````text
```mermaid
flowchart TD
	n0["build"]
	n1["deploy"]
	...
```
````

## Next steps

- [Concepts](concepts.md) — vertices, edges, direction, and identity.
- [Walking & execution](walking.md) — errors, tolerance, mid-walk updates.
- [Algorithms](algorithms.md) — sorting, reduction, traversal.
