# Walking & execution

`AcyclicGraph.Walk` and the lower-level `Walker` execute every vertex of a
graph in parallel, in dependency order.

## Execution model

Each vertex gets its own goroutine. A vertex blocks until every vertex it
depends on has finished, then runs the callback:

```mermaid
sequenceDiagram
    participant fetch
    participant build
    participant test
    participant lint
    Note over fetch: no dependencies — runs immediately
    fetch->>build: done
    Note over build: runs
    build->>test: done
    build->>lint: done
    par concurrent
        Note over test: runs
    and
        Note over lint: runs
    end
```

Vertices with no dependency relationship run concurrently. To limit
parallelism, set `Concurrency` on a `Walker` before its first `Update`:

```go
w := &dag.Walker{
    Callback:    run,
    Reverse:     true,
    Concurrency: 4, // at most 4 callbacks at a time; 0 means unlimited
}
w.Update(&g)
err := w.Wait()
```

Dependency ordering is unaffected — the limit only caps how many callbacks
execute simultaneously.

`Walk` refuses a graph that contains a cycle or a self-reference: it runs
nothing and returns the validation error. (Walking such a graph would
otherwise wait forever, since every vertex on a cycle waits for another.)

## Cancellation

`WalkContext` ties a walk to a `context.Context`. Once the context ends, no
further callback starts; callbacks already running are not interrupted, so
check the context inside long-running callbacks too. The context error is
joined into the result:

```go
ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
defer cancel()

err := g.WalkContext(ctx, func(v dag.Vertex) error {
    return run(ctx, v)
})
// on timeout: errors.Is(err, context.DeadlineExceeded) == true
```

The lower-level equivalent is `Walker.Cancel`, which stops scheduling new
vertices; `Wait` still waits for callbacks already in flight. Vertices
skipped by cancellation record no result and no error.

## Errors cascade

When a callback returns an error, every vertex that depends on the failed
one — directly or transitively — is **skipped**. Independent branches keep
running. `Walk` returns all callback errors joined with `errors.Join`,
ordered by vertex name:

```mermaid
flowchart TD
    deploy:::skipped --> test1[test]:::skipped
    deploy --> lint:::skipped
    test1 --> build:::failed
    lint --> build
    build --> fetch:::ok
    docs:::ok --> fetch

    classDef ok fill:#2f855a,color:#fff
    classDef failed fill:#c53030,color:#fff
    classDef skipped fill:#a0aec0,color:#fff
```

Here `build` failed, so everything that depends on it — `test`, `lint`, and
`deploy` — is skipped. `docs` only depends on `fetch`, so it runs to
completion regardless. Check for a specific failure with `errors.Is`.

## Tolerating upstream failures

A vertex can opt in to running even when a dependency failed by
implementing `dag.TolerantVertex`:

```go
type cleanup struct{}

func (c *cleanup) Name() string { return "cleanup" }

// Run no matter what happened upstream.
func (c *cleanup) AllowUpstreamFailure(dag.Vertex) bool { return true }
```

The tolerant vertex executes, but the upstream failure still cascades
through it: vertices that depend on the tolerant vertex are skipped unless
they are tolerant themselves. `AllowUpstreamFailure` receives the failed
dependency, so tolerance can be selective.

## Direction: Walk vs Walker

`AcyclicGraph.Walk` uses the library's dependency convention — an edge's
**target** runs before its **source** (the source depends on the target).

The `Walker` type exposes this as the `Reverse` flag:

| | edge `a -> b` | used by |
|---|---|---|
| `Reverse: true` | `b` runs first (a depends on b) | `AcyclicGraph.Walk` |
| `Reverse: false` | `a` runs first (b depends on a) | data-flow style graphs |

## Updating a walk in progress

`Walker` supports changing the graph *while it executes* — the feature
Terraform uses to expand its graph during an apply:

```go
w := &dag.Walker{Callback: run, Reverse: true}
w.Update(&g)          // start executing g

g.Add("extra")        // grow the graph…
g.Connect(dag.BasicEdge("extra", "build"))
w.Update(&g)          // …and tell the walker

err := w.Wait()       // waits for everything, including "extra"
```

Rules of mid-walk updates:

- A **new vertex** starts executing as soon as its dependencies allow.
- A **removed vertex** that has not started yet is cancelled; if it already
  ran, its result (including any error) is kept.
- **Edge changes** for a vertex that has not started yet take effect
  immediately; changing edges of a vertex that already ran has no effect.
- Call `Wait` only after the final `Update`.

```mermaid
flowchart LR
    u1[Update #35;1<br/>a] --> w[walk running] --> u2[Update #35;2<br/>a, b, b→a] --> w2[b waits for a<br/>then runs] --> done[Wait returns]
```
