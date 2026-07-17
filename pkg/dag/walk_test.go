// SPDX-License-Identifier: MIT

package dag

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// orderRecorder records the order in which vertices are visited, safely
// across goroutines.
type orderRecorder struct {
	mu    sync.Mutex
	order []string
	pos   map[string]int
}

func newOrderRecorder() *orderRecorder {
	return &orderRecorder{pos: make(map[string]int)}
}

func (r *orderRecorder) record(v Vertex) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := VertexName(v)
	r.pos[name] = len(r.order)
	r.order = append(r.order, name)
}

func (r *orderRecorder) visited(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.pos[name]
	return ok
}

// assertBefore fails unless a was visited before b.
func (r *orderRecorder) assertBefore(t *testing.T, a, b string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	pa, oka := r.pos[a]
	pb, okb := r.pos[b]
	if !oka || !okb {
		t.Fatalf("expected both %q and %q to be visited (order: %v)", a, b, r.order)
	}
	if pa >= pb {
		t.Fatalf("expected %q before %q (order: %v)", a, b, r.order)
	}
}

func TestAcyclicGraphWalkOrder(t *testing.T) {
	// a depends on b and c, which both depend on d: d runs first, a last.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"a", "c"},
		[2]string{"b", "d"},
		[2]string{"c", "d"},
	)

	rec := newOrderRecorder()
	if err := g.Walk(func(v Vertex) error {
		rec.record(v)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if len(rec.order) != 4 {
		t.Fatalf("expected 4 visits, got %v", rec.order)
	}
	rec.assertBefore(t, "d", "b")
	rec.assertBefore(t, "d", "c")
	rec.assertBefore(t, "b", "a")
	rec.assertBefore(t, "c", "a")
}

func TestAcyclicGraphWalkParallel(t *testing.T) {
	// 10 independent vertices must be in flight at the same time.
	var g AcyclicGraph
	const n = 10
	for i := range n {
		g.Add(i)
	}

	var mu sync.Mutex
	running, peak := 0, 0
	if err := g.Walk(func(Vertex) error {
		mu.Lock()
		running++
		if running > peak {
			peak = running
		}
		mu.Unlock()

		time.Sleep(20 * time.Millisecond)

		mu.Lock()
		running--
		mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if peak < 2 {
		t.Fatalf("expected parallel execution, peak concurrency was %d", peak)
	}
}

func TestAcyclicGraphWalkError(t *testing.T) {
	// a depends on b depends on c; c fails, so b and a must be skipped.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "c"},
	)

	failure := errors.New("boom")
	rec := newOrderRecorder()
	err := g.Walk(func(v Vertex) error {
		rec.record(v)
		if v == "c" {
			return failure
		}
		return nil
	})

	if !errors.Is(err, failure) {
		t.Fatalf("expected walk error to wrap the callback error, got %v", err)
	}
	if rec.visited("a") || rec.visited("b") {
		t.Fatalf("expected a and b to be skipped, visited %v", rec.order)
	}
	if strings.Count(err.Error(), "\n") != 0 {
		t.Fatalf("expected a single error, got:\n%v", err)
	}
}

func TestAcyclicGraphWalkErrorPartial(t *testing.T) {
	// Failure on one branch must not stop the independent branch.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"x", "y"},
	)

	rec := newOrderRecorder()
	err := g.Walk(func(v Vertex) error {
		rec.record(v)
		if v == "b" {
			return errors.New("boom")
		}
		return nil
	})

	if err == nil {
		t.Fatal("expected an error")
	}
	if !rec.visited("x") || !rec.visited("y") {
		t.Fatalf("expected independent branch to complete, visited %v", rec.order)
	}
	if rec.visited("a") {
		t.Fatalf("expected a to be skipped, visited %v", rec.order)
	}
}

// tolerantVertex tolerates failures in every dependency.
type tolerantVertex struct{ name string }

func (v *tolerantVertex) Name() string                     { return v.name }
func (v *tolerantVertex) AllowUpstreamFailure(Vertex) bool { return true }

func TestAcyclicGraphWalkTolerant(t *testing.T) {
	// tolerant depends on failing "b" and still runs; "top" depends on
	// tolerant and must be skipped because the failure cascades.
	tolerant := &tolerantVertex{name: "tolerant"}
	var g AcyclicGraph
	g.Add("top")
	g.Add(tolerant)
	g.Add("b")
	g.Connect(BasicEdge("top", tolerant))
	g.Connect(BasicEdge(tolerant, "b"))

	failure := errors.New("boom")
	rec := newOrderRecorder()
	err := g.Walk(func(v Vertex) error {
		rec.record(v)
		if v == "b" {
			return failure
		}
		return nil
	})

	if !errors.Is(err, failure) {
		t.Fatalf("expected walk error to wrap the failure, got %v", err)
	}
	if !rec.visited("tolerant") {
		t.Fatal("expected tolerant vertex to run despite upstream failure")
	}
	if rec.visited("top") {
		t.Fatal("expected top to be skipped: failures cascade past tolerant vertices")
	}
}

func TestWalkerUpdateMidWalk(t *testing.T) {
	// Start walking a single vertex that blocks until we've added a second
	// vertex depending on it; the second vertex must then execute.
	var g AcyclicGraph
	g.Add("a")

	release := make(chan struct{})
	rec := newOrderRecorder()

	w := &Walker{
		Reverse: true,
		Callback: func(v Vertex) error {
			if v == "a" {
				<-release
			}
			rec.record(v)
			return nil
		},
	}
	w.Update(&g)

	g.Add("b")
	g.Connect(BasicEdge("b", "a"))
	w.Update(&g)
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	rec.assertBefore(t, "a", "b")
}

func TestWalkerRemoveVertexMidWalk(t *testing.T) {
	// b depends on a; while a blocks, remove b. b must never run.
	var g AcyclicGraph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("b", "a"))

	release := make(chan struct{})
	rec := newOrderRecorder()

	w := &Walker{
		Reverse: true,
		Callback: func(v Vertex) error {
			if v == "a" {
				<-release
			}
			rec.record(v)
			return nil
		},
	}
	w.Update(&g)

	g.Remove("b")
	w.Update(&g)
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if rec.visited("b") {
		t.Fatal("expected removed vertex b to be skipped")
	}
	if !rec.visited("a") {
		t.Fatal("expected a to run")
	}
}

func TestWalkerForward(t *testing.T) {
	// With Reverse false, an edge's target depends on its source: for
	// a -> b, a runs first.
	var g AcyclicGraph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("a", "b"))

	rec := newOrderRecorder()
	w := NewWalker(func(v Vertex) error {
		rec.record(v)
		return nil
	})
	w.Update(&g)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	rec.assertBefore(t, "a", "b")
}

func TestWalkerConcurrencyLimit(t *testing.T) {
	// 10 independent vertices with Concurrency 2: never more than 2 in
	// flight at once.
	var g AcyclicGraph
	for i := range 10 {
		g.Add(i)
	}

	var mu sync.Mutex
	running, peak := 0, 0
	w := &Walker{
		Concurrency: 2,
		Callback: func(Vertex) error {
			mu.Lock()
			running++
			if running > peak {
				peak = running
			}
			mu.Unlock()

			time.Sleep(10 * time.Millisecond)

			mu.Lock()
			running--
			mu.Unlock()
			return nil
		},
	}
	w.Update(&g)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if peak > 2 {
		t.Fatalf("expected at most 2 concurrent callbacks, got %d", peak)
	}
	if peak < 2 {
		t.Fatalf("expected the limit to be reached, peak was %d", peak)
	}
}

func TestAcyclicGraphWalkEmpty(t *testing.T) {
	var g AcyclicGraph
	if err := g.Walk(func(Vertex) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func ExampleAcyclicGraph_Walk() {
	var g AcyclicGraph
	g.Add("deploy")
	g.Add("build")
	g.Add("test")
	// deploy depends on test, test depends on build.
	g.Connect(BasicEdge("deploy", "test"))
	g.Connect(BasicEdge("test", "build"))

	_ = g.Walk(func(v Vertex) error {
		fmt.Println(v)
		return nil
	})
	// Output:
	// build
	// test
	// deploy
}
