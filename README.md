# dag

[![ci](https://github.com/Rangertaha/dag/actions/workflows/ci.yml/badge.svg)](https://github.com/Rangertaha/dag/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Rangertaha/dag/pkg/dag.svg)](https://pkg.go.dev/github.com/Rangertaha/dag/pkg/dag)
[![Go Report Card](https://goreportcard.com/badge/github.com/Rangertaha/dag)](https://goreportcard.com/report/github.com/Rangertaha/dag)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

A Go library for building directed acyclic graphs (DAGs) and executing them
in parallel, in dependency order. The API is modeled on the `dag` package
HashiCorp Terraform uses internally to plan and apply infrastructure, but
this is an independent MIT-licensed implementation with no Terraform
dependencies — walk callbacks return plain `error` values.

```mermaid
flowchart TD
    deploy --> test1[test]
    deploy --> lint
    test1 --> build
    lint --> build
    build --> fetch[fetch sources]
```

With the graph above, `Walk` runs `fetch` first, then `build`, then `test`
and `lint` **concurrently**, and finally `deploy` — and if `build` fails,
everything that depends on it is skipped automatically.

## Features

- **Graph & AcyclicGraph** — vertices can be any Go value; edges express
  dependencies (`source` depends on `target`).
- **Parallel walk** — every vertex runs as soon as its dependencies finish;
  independent vertices run concurrently, with an optional concurrency
  limit. Errors cascade: dependents of a failed vertex are skipped, and all
  errors are joined into one. Cyclic graphs are rejected instead of
  deadlocking.
- **Cancellation** — `WalkContext` ties a walk to a `context.Context`;
  `Walker.Cancel` stops a walk directly.
- **Live updates** — the lower-level `Walker` accepts graph updates *during*
  a walk: add or remove vertices and edges mid-execution.
- **Validation** — cycle detection (Tarjan's strongly connected components),
  self-reference detection, and single-root validation.
- **Graph algorithms** — topological sort, transitive reduction, ancestors /
  descendants, depth- and breadth-first walks in both directions.
- **Rendering** — export any graph as [Graphviz DOT](https://graphviz.org)
  or [Mermaid](https://mermaid.js.org) for embedding in Markdown.

## Installation

```sh
go get github.com/Rangertaha/dag
```

## Quick start

```go
package main

import (
	"fmt"

	"github.com/Rangertaha/dag/pkg/dag"
)

func main() {
	var g dag.AcyclicGraph
	g.Add("build")
	g.Add("test")
	g.Add("deploy")

	// deploy depends on test, test depends on build.
	g.Connect(dag.BasicEdge("deploy", "test"))
	g.Connect(dag.BasicEdge("test", "build"))

	if err := g.Validate(); err != nil {
		panic(err)
	}

	// Runs build, then test, then deploy. Independent vertices
	// would run concurrently.
	err := g.Walk(func(v dag.Vertex) error {
		fmt.Println("running:", v)
		return nil
	})
	if err != nil {
		panic(err)
	}
}
```

### Error handling

A failing vertex skips everything that depends on it; unrelated branches
keep running. `Walk` returns all callback errors joined together:

```go
err := g.Walk(func(v dag.Vertex) error {
	if v == "test" {
		return fmt.Errorf("tests failed")
	}
	return nil
})
// err contains "tests failed"; "deploy" was never run.
```

A vertex can opt in to running despite upstream failures by implementing
`dag.TolerantVertex`; the failure still cascades past it to its dependents.

### Rendering

```go
fmt.Println(string(g.Mermaid(nil))) // Mermaid flowchart for Markdown
fmt.Println(string(g.Dot(nil)))     // Graphviz DOT
fmt.Println(g.String())             // plain-text adjacency listing
```

## Documentation

- [Getting started](docs/getting-started.md) — building, validating, and
  walking graphs.
- [Concepts](docs/concepts.md) — vertices, edges, dependency direction, and
  hashing, with diagrams.
- [Walking & execution](docs/walking.md) — the parallel walker, error
  cascading, tolerant vertices, and mid-walk updates.
- [Algorithms](docs/algorithms.md) — topological sort, transitive
  reduction, cycle detection, and traversals.
- [API reference](https://pkg.go.dev/github.com/Rangertaha/dag/pkg/dag) —
  full godoc.

## Development

```sh
make help   # list all targets
make all    # fmt-check, vet, lint, test, build
make test   # go test -race ./...
```

Releases are tagged (`make bump`) and published by the
[release workflow](.github/workflows/release.yml).

## Acknowledgements

The API design follows the `internal/dag` package of
[HashiCorp Terraform](https://github.com/hashicorp/terraform). This project
contains no Terraform code; it is a clean-room, MIT-licensed implementation.

## License

[MIT](LICENSE)
