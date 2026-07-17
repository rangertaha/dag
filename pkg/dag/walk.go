// SPDX-License-Identifier: MIT

package dag

import (
	"errors"
	"sort"
	"sync"
)

// errUpstreamFailure is recorded for a vertex that was not (or only
// tolerantly) executed because something it depends on failed. It exists so
// failures cascade through the graph; Wait filters these out of the final
// error since the original failure is already reported.
var errUpstreamFailure = errors.New("upstream dependencies failed")

// depResult is the outcome of waiting on a vertex's dependencies.
type depResult int

const (
	// depSuccess: every dependency completed without error.
	depSuccess depResult = iota
	// depHardFailure: a dependency failed; the vertex must not run.
	depHardFailure
	// depSoftFailure: a dependency failed but the vertex tolerates it; the
	// vertex runs, and the failure still cascades to its dependents.
	depSoftFailure
)

// Walker executes every vertex of a graph in parallel, in dependency order:
// a vertex runs only once every vertex it depends on has completed, and
// independent vertices run concurrently.
//
// Update populates the walker from a graph and may be called again — even
// mid-walk — to add or remove vertices and edges. A removed vertex that has
// not started yet is cancelled; one that already ran keeps its recorded
// result. Changing the edges of a vertex that already ran has no effect.
//
// The zero value is not ready for use until Callback is set; construct with
// NewWalker or a struct literal, call Update at least once, then Wait.
// A walker is valid for a single walk.
type Walker struct {
	// Callback is invoked once for each vertex.
	Callback WalkFunc

	// Reverse selects which end of an edge is the dependency. When false,
	// an edge's target depends on its source. When true, the source depends
	// on the target — the convention used by AcyclicGraph.Walk.
	Reverse bool

	// Concurrency, when positive, limits how many callbacks run at once.
	// Zero means unlimited. It must be set before the first Update.
	Concurrency int

	// sem enforces Concurrency; created on the first Update.
	sem chan struct{}

	// cancelAll is closed by Cancel to stop the whole walk; cancelled
	// records that it happened. Guarded by mu.
	cancelAll chan struct{}
	cancelled bool

	// mu guards the graph bookkeeping below. Only Update mutates it.
	mu       sync.Mutex
	vertices Set
	edges    Set
	states   map[Vertex]*walkerState

	// pending tracks unfinished vertices; Wait blocks on it. Update adds to
	// it before launching each vertex goroutine.
	pending sync.WaitGroup

	// resultMu guards results and upstreamFailed.
	resultMu       sync.Mutex
	results        map[Vertex]error
	upstreamFailed map[Vertex]struct{}
}

// NewWalker returns a Walker with the given callback, applying any options.
func NewWalker(cb WalkFunc, opts ...func(*Walker)) *Walker {
	w := &Walker{Callback: cb}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// walkerState is the per-vertex bookkeeping of a walk.
type walkerState struct {
	// done is closed when the vertex has finished, whether it ran, failed,
	// or was cancelled. cancel is closed to cancel a vertex that has not
	// run yet. Both are write-once and need no lock.
	done   chan struct{}
	cancel chan struct{}

	// mu guards gen, the current generation of dependency waiting. Update
	// installs a new generation whenever the vertex's dependencies change.
	mu  sync.Mutex
	gen *depGeneration

	// deps maps each dependency vertex to its done channel. Only Update
	// reads or writes it, under the walker's mu.
	deps map[Vertex]chan struct{}
}

// depGeneration represents one round of waiting for a vertex's dependencies.
// Each time the dependency set changes, the old generation is retired and a
// new one installed.
type depGeneration struct {
	// result receives exactly one value once the generation's dependencies
	// resolve. Buffered so the waiter never blocks on a retired generation.
	result chan depResult
	// superseded is closed when a newer generation replaces this one.
	superseded chan struct{}
	// cancel is closed to stop this generation's waiter goroutine.
	cancel chan struct{}
}

func (w *Walker) init() {
	if w.vertices == nil {
		w.vertices = make(Set)
	}
	if w.edges == nil {
		w.edges = make(Set)
	}
	if w.states == nil {
		w.states = make(map[Vertex]*walkerState)
	}
	if w.sem == nil && w.Concurrency > 0 {
		w.sem = make(chan struct{}, w.Concurrency)
	}
	if w.cancelAll == nil {
		w.cancelAll = make(chan struct{})
	}
}

// Cancel stops the walk: vertices that have not started yet are skipped and
// record no result. Callbacks already running are not interrupted; Wait
// still waits for them. Cancelling more than once is a no-op.
func (w *Walker) Cancel() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.init()
	if !w.cancelled {
		w.cancelled = true
		close(w.cancelAll)
	}
}

// Update diffs the given graph against the walker's current state and
// applies the changes: new vertices begin executing (once their
// dependencies allow), removed vertices are cancelled, and changed edges
// restart the affected dependency waits. It returns as soon as the walker
// is updated; it does not wait for the walk.
//
// Update is safe to call concurrently and at any time during a walk.
func (w *Walker) Update(g *AcyclicGraph) {
	var vertices, edges Set
	if g != nil {
		vertices, edges = g.vertices, g.edges
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	w.init()

	newVerts := vertices.Difference(w.vertices)
	oldVerts := w.vertices.Difference(vertices)
	newEdges := edges.Difference(w.edges)
	oldEdges := w.edges.Difference(edges)

	// Register new vertices first so edges between them can be wired up.
	for _, v := range newVerts {
		w.pending.Add(1)
		w.vertices.Add(v)
		w.states[v] = &walkerState{
			done:   make(chan struct{}),
			cancel: make(chan struct{}),
			deps:   make(map[Vertex]chan struct{}),
		}
	}

	// Cancel and drop removed vertices.
	for _, raw := range oldVerts {
		v := raw.(Vertex)
		if state, ok := w.states[v]; ok {
			close(state.cancel)
			delete(w.states, v)
		}
		w.vertices.Delete(raw)
	}

	// Rewire dependencies, remembering which vertices were affected.
	changed := make(Set)
	for _, raw := range newEdges {
		edge := raw.(Edge)
		waiter, dep := w.edgeParts(edge)

		waiterState, ok := w.states[waiter]
		if !ok {
			continue
		}
		depState, ok := w.states[dep]
		if !ok {
			continue
		}

		waiterState.deps[dep] = depState.done
		changed.Add(waiter)
		w.edges.Add(raw)
	}
	for _, raw := range oldEdges {
		edge := raw.(Edge)
		waiter, dep := w.edgeParts(edge)

		waiterState, ok := w.states[waiter]
		if !ok {
			continue
		}

		delete(waiterState.deps, dep)
		changed.Add(waiter)
		w.edges.Delete(raw)
	}

	// Start a fresh dependency wait for every vertex whose dependencies
	// changed.
	for _, raw := range changed {
		v := raw.(Vertex)
		if state, ok := w.states[v]; ok {
			w.restartDepWait(v, state)
		}
	}

	// Launch the new vertices last, after their dependency waits exist.
	for _, raw := range newVerts {
		v := raw.(Vertex)
		go w.runVertex(v, w.states[v])
	}
}

// edgeParts splits an edge into the waiting vertex and its dependency,
// according to the walker's direction.
func (w *Walker) edgeParts(e Edge) (waiter, dep Vertex) {
	if w.Reverse {
		return e.Source(), e.Target()
	}
	return e.Target(), e.Source()
}

// restartDepWait retires the vertex's current dependency generation and
// starts a waiter for a new one reflecting the current dependency set.
// Called with w.mu held.
func (w *Walker) restartDepWait(v Vertex, state *walkerState) {
	gen := &depGeneration{
		result:     make(chan depResult, 1),
		superseded: make(chan struct{}),
		cancel:     make(chan struct{}),
	}
	deps := make(map[Vertex]chan struct{}, len(state.deps))
	for dep, done := range state.deps {
		deps[dep] = done
	}

	state.mu.Lock()
	old := state.gen
	state.gen = gen
	state.mu.Unlock()

	if old != nil {
		close(old.superseded)
		close(old.cancel)
	}

	go w.waitDeps(v, deps, gen)
}

// waitDeps waits for every dependency of v to finish, then reports whether
// v may run based on the dependencies' recorded results.
func (w *Walker) waitDeps(v Vertex, deps map[Vertex]chan struct{}, gen *depGeneration) {
	for _, done := range deps {
		select {
		case <-done:
		case <-gen.cancel:
			// Retired mid-wait; report a failure so nothing runs off a
			// stale generation. The vertex only honors the latest one.
			gen.result <- depHardFailure
			return
		}
	}

	w.resultMu.Lock()
	defer w.resultMu.Unlock()

	tolerated := false
	for dep := range deps {
		if w.results[dep] == nil {
			continue
		}
		if tv, ok := v.(TolerantVertex); ok && tv.AllowUpstreamFailure(dep) {
			tolerated = true
			continue
		}
		gen.result <- depHardFailure
		return
	}

	if tolerated {
		gen.result <- depSoftFailure
		return
	}
	gen.result <- depSuccess
}

// runVertex is the goroutine body for a single vertex: it waits out every
// generation of dependency changes, then runs the callback and records the
// result.
func (w *Walker) runVertex(v Vertex, state *walkerState) {
	defer w.pending.Done()
	defer close(state.done)

	// Wait for dependencies, re-waiting whenever Update installs a new
	// generation. A vertex with no dependencies has no generation and falls
	// straight through.
	res := depSuccess
	var current *depGeneration
	for {
		state.mu.Lock()
		latest := state.gen
		state.mu.Unlock()

		if latest == current {
			// The result we hold is from the latest generation; done.
			break
		}
		current = latest

		select {
		case <-state.cancel:
			return
		case <-w.cancelAll:
			return
		case res = <-current.result:
			// Loop to confirm this generation wasn't superseded while we
			// waited.
		case <-current.superseded:
			// A newer generation exists; loop to pick it up.
		}
	}

	// Dependencies may resolve at the same moment the vertex is removed or
	// the walk cancelled; prefer the cancellation.
	select {
	case <-state.cancel:
		return
	case <-w.cancelAll:
		return
	default:
	}

	var err error
	if res == depSuccess || res == depSoftFailure {
		if w.sem != nil {
			select {
			case w.sem <- struct{}{}:
				defer func() { <-w.sem }()
			case <-state.cancel:
				return
			case <-w.cancelAll:
				return
			}
		}
		err = w.Callback(v)
	}

	upstreamFailed := false
	if res == depHardFailure || res == depSoftFailure {
		// Record a failure even when the callback succeeded, so the
		// failure keeps cascading to this vertex's dependents.
		err = errors.Join(err, errUpstreamFailure)
		upstreamFailed = true
	}

	w.resultMu.Lock()
	if w.results == nil {
		w.results = make(map[Vertex]error)
	}
	w.results[v] = err
	if upstreamFailed {
		if w.upstreamFailed == nil {
			w.upstreamFailed = make(map[Vertex]struct{})
		}
		w.upstreamFailed[v] = struct{}{}
	}
	w.resultMu.Unlock()
}

// Wait blocks until every vertex known to the walker has finished, then
// returns the callback errors joined together, ordered by vertex name.
// Errors from vertices that only failed because of an upstream failure are
// excluded, since the upstream error is already included.
//
// If more Updates are coming, call Wait only after the last of them.
func (w *Walker) Wait() error {
	w.pending.Wait()

	w.resultMu.Lock()
	defer w.resultMu.Unlock()

	type failure struct {
		name string
		err  error
	}
	var failures []failure
	for v, err := range w.results {
		if err == nil {
			continue
		}
		if _, ok := w.upstreamFailed[v]; ok {
			continue
		}
		failures = append(failures, failure{name: VertexName(v), err: err})
	}
	sort.Slice(failures, func(i, j int) bool { return failures[i].name < failures[j].name })

	errs := make([]error, len(failures))
	for i, f := range failures {
		errs[i] = f.err
	}
	return errors.Join(errs...)
}
