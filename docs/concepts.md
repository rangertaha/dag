# Concepts

## Vertices

A vertex (`dag.Vertex`) is any Go value:

```go
g.Add("build")          // a string
g.Add(42)               // an int
g.Add(&Task{ID: "x"})   // your own type
```

### Identity and hashing

The graph deduplicates vertices by key:

- If the value implements `dag.Hashable`, its `Hashcode()` is the key.
- Otherwise the value itself is the key, and it must be **comparable**
  (usable as a Go map key).

```go
type Task struct {
    ID   string
    Meta map[string]string // not comparable, not part of identity
}

func (t *Task) Hashcode() interface{} { return t.ID }
```

Two values with the same hashcode are the same vertex — adding both keeps
only one.

### Naming

Rendering (`String`, `Dot`, `Mermaid`) labels each vertex with, in order of
preference: its `Name()` if it implements `dag.NamedVertex`, its `String()`
if it implements `fmt.Stringer`, or `fmt.Sprintf("%v", vertex)`.

## Edges and direction

An edge points from **source** to **target**, and the convention throughout
the library is:

> **The source depends on the target.**

```go
g.Connect(dag.BasicEdge("app", "database"))
// "app" depends on "database": the database is set up first.
```

```mermaid
flowchart LR
    app -- "depends on" --> database
```

Only one edge can exist between a pair of vertices; connecting the same pair
again is a no-op.

Two families of methods look at the two ends of a vertex's edges:

```mermaid
flowchart TD
    x[dependents<br/><i>UpEdges</i>] --> v((v)) --> y[dependencies<br/><i>DownEdges</i>]
```

| Method | Returns |
|---|---|
| `DownEdges(v)` | what `v` depends on (targets of edges from `v`) |
| `UpEdges(v)` | what depends on `v` (sources of edges into `v`) |
| `Ancestors(v)` | everything reachable *down* from `v`, transitively |
| `Descendants(v)` | everything reachable *up* from `v`, transitively |

Note the Terraform-inherited naming: *ancestors* are dependencies (they must
exist first), *descendants* are dependents.

## Graph vs AcyclicGraph

- `dag.Graph` — the base directed graph: vertices, edges, adjacency,
  rendering. Cycles are allowed.
- `dag.AcyclicGraph` — embeds `Graph` and adds everything that assumes a
  DAG: `Validate`, `Walk`, topological sorts, transitive reduction,
  ancestor/descendant queries.

`AcyclicGraph` does not *prevent* you from adding a cycle — `Validate`
detects it:

```go
g.Connect(dag.BasicEdge("a", "b"))
g.Connect(dag.BasicEdge("b", "a"))
err := g.Validate() // "cycle: a, b"
```

Cycle detection uses Tarjan's strongly connected components algorithm,
exposed directly as `dag.StronglyConnected` — see
[Algorithms](algorithms.md).

## The root

A valid DAG in this library has exactly one **root**: the single vertex that
nothing else depends on (no up edges). `Root()` finds it; `Validate` errors
if there are zero or several. When your workload naturally has several
top-level vertices, add a synthetic root that depends on all of them:

```mermaid
flowchart TD
    root([root]) --> a
    root --> b
    a --> shared
    b --> shared
```

## Sets

`dag.Set` is the unordered collection used throughout the API. It supports
`Add`, `Delete`, `Include`, `Intersection`, `Difference`, `Filter`, `Len`,
`Copy`, and iteration via `List()` (a Go 1.23 `iter.Seq`). Convert to a
slice with `dag.AsVertexList(set)`.
