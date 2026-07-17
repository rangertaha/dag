# Algorithms

Everything here operates on an `AcyclicGraph` unless noted otherwise.

## Topological sort

`TopologicalOrder` returns the vertices so that every edge's **source comes
before its target** (dependents before dependencies);
`ReverseTopologicalOrder` is the execution order — dependencies first:

```go
order := g.ReverseTopologicalOrder() // e.g. [fetch build test deploy]
```

Both are DFS-based, return *a* valid order (not a canonical one), and panic
on a cycle — call `Validate` first on untrusted graphs.

## Transitive reduction

`TransitiveReduction()` mutates the graph in place, removing every edge that
is implied by a longer path. Reachability is unchanged:

```mermaid
flowchart LR
    subgraph before
        a1[a] --> b1[b] --> c1[c]
        a1 --> c1
    end
    subgraph after
        a2[a] --> b2[b] --> c2[c]
    end
    before -.-> after
```

The direct edge `a -> c` is dropped because `c` stays reachable through
`b`. Terraform does the same thing before rendering its graphs — it makes
large DAGs dramatically more readable. Complexity is O(V·(V+E)); the graph
must already be acyclic.

## Cycle detection

`StronglyConnected(&g.Graph)` runs Tarjan's algorithm and returns the
strongly connected components. Any component with more than one vertex is a
cycle; `Cycles()` returns exactly those, and `Validate()` formats them into
an error:

```mermaid
flowchart LR
    a --> b --> c --> a
    c --> d

    classDef cyc fill:#c53030,color:#fff
    class a,b,c cyc
```

```text
cycle:
  a
  b
  c
```

Self-references (`a -> a`) form a single-vertex component, so they are not
reported by `Cycles`; `Validate` checks them separately.

## Traversals

Four directed traversals, each visiting every reachable vertex exactly once
and reporting its depth from the starting set:

| Method | Direction | Discipline |
|---|---|---|
| `DepthFirstWalk` | down (dependencies) | stack |
| `ReverseDepthFirstWalk` | up (dependents) | stack |
| `BreadthFirstWalk` | down (dependencies) | queue |
| `ReverseBreadthFirstWalk` | up (dependents) | queue |

```go
start := make(dag.Set)
start.Add("deploy")
g.DepthFirstWalk(start, func(v dag.Vertex, depth int) error {
    fmt.Println(strings.Repeat("  ", depth), v)
    return nil
})
```

On top of these, higher-level queries:

- `Ancestors(v...)` / `Descendants(v)` — everything reachable down / up.
- `FirstAncestorsWith(v, match)` / `FirstDescendantsWith(v, match)` — the
  first matching vertex on each branch, stopping the branch at the match.
- `MatchAncestor(v, match)` / `MatchDescendant(v, match)` — boolean
  reachability tests with early exit.

## Rendering

`Graph.Dot(nil)` produces Graphviz DOT and `Graph.Mermaid(nil)` produces a
Mermaid flowchart; `Graph.String()` produces a plain-text adjacency listing.
All three are deterministic — vertices and edges are sorted by name — so
their output is stable across runs and safe to diff or golden-test against.

Pass `&dag.DotOpts{DrawCycles: true}` to either renderer to highlight edges
that participate in a cycle (including self-references) in red — handy for
showing *why* `Validate` failed.

```sh
# render a PNG with graphviz
go run ./yourtool | dot -Tpng -o graph.png
```
