// SPDX-License-Identifier: MIT

package dag

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAcyclicGraphReverseBreadthFirstWalk(t *testing.T) {
	// a depends on b and c; both depend on d. BFS up from d must visit a
	// last.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"a", "c"},
		[2]string{"b", "d"},
		[2]string{"c", "d"},
	)

	var visited []string
	start := make(Set)
	start.Add("d")
	err := g.ReverseBreadthFirstWalk(start, func(v Vertex, _ int) error {
		visited = append(visited, v.(string))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(visited) != 4 || visited[0] != "d" || visited[len(visited)-1] != "a" {
		t.Fatalf("unexpected visit order: %v", visited)
	}
}

func TestDirectedGraph(t *testing.T) {
	var g Graph
	if g.DirectedGraph() != Grapher(&g) {
		t.Fatal("expected Graph.DirectedGraph to return itself")
	}

	var ag AcyclicGraph
	if ag.DirectedGraph() != Grapher(&ag) {
		t.Fatal("expected AcyclicGraph.DirectedGraph to return itself")
	}
}

func TestGraphReplaceSelf(t *testing.T) {
	var g Graph
	g.Add("a")
	if !g.Replace("a", "a") {
		t.Fatal("expected replacing a vertex with itself to report success")
	}
	if !g.HasVertex("a") || len(g.Vertices()) != 1 {
		t.Fatal("expected graph to be unchanged")
	}
}

type stringerVertex struct{}

func (stringerVertex) String() string { return "stringy" }

func TestVertexNameStringer(t *testing.T) {
	if got := VertexName(stringerVertex{}); got != "stringy" {
		t.Fatalf("expected stringy, got %q", got)
	}
}

func TestSetListEarlyStop(t *testing.T) {
	s := makeSet("a", "b", "c")
	count := 0
	for range s.List() {
		count++
		break
	}
	if count != 1 {
		t.Fatalf("expected iteration to stop after 1 element, got %d", count)
	}
}

func TestWalkSortedDeterministic(t *testing.T) {
	// With the sorted flag, sibling vertices are expanded in name order, so
	// the traversal is fully deterministic.
	g := testGraph(
		[2]string{"a", "c"},
		[2]string{"a", "b"},
		[2]string{"a", "d"},
	)

	start := make(Set)
	start.Add("a")
	for range 5 {
		var visited []string
		err := g.walk(breadthFirst|downOrder, true, start, func(v Vertex, _ int) error {
			visited = append(visited, v.(string))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(visited, []string{"a", "b", "c", "d"}) {
			t.Fatalf("unexpected visit order: %v", visited)
		}
	}
}

func TestNewWalkerOptions(t *testing.T) {
	w := NewWalker(nil, func(w *Walker) { w.Reverse = true })
	if !w.Reverse {
		t.Fatal("expected option to be applied")
	}
}

func TestAcyclicGraphWalkCycleError(t *testing.T) {
	// A cyclic graph must fail fast instead of deadlocking the walk.
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "a"},
	)

	ran := false
	err := g.Walk(func(Vertex) error {
		ran = true
		return nil
	})
	if err == nil {
		t.Fatal("expected an error walking a cyclic graph")
	}
	if ran {
		t.Fatal("expected no vertex to run on a cyclic graph")
	}
}

func TestWalkerCancel(t *testing.T) {
	// b depends on a; cancel while a is running: a finishes, b never runs.
	var g AcyclicGraph
	g.Add("a")
	g.Add("b")
	g.Connect(BasicEdge("b", "a"))

	started := make(chan struct{})
	release := make(chan struct{})
	rec := newOrderRecorder()

	w := &Walker{
		Reverse: true,
		Callback: func(v Vertex) error {
			if v == "a" {
				close(started)
				<-release
			}
			rec.record(v)
			return nil
		},
	}
	w.Update(&g)

	<-started
	w.Cancel()
	w.Cancel() // second cancel is a no-op
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if !rec.visited("a") {
		t.Fatal("expected running vertex a to finish")
	}
	if rec.visited("b") {
		t.Fatal("expected b to be skipped after Cancel")
	}
}

func TestAcyclicGraphWalkContext(t *testing.T) {
	// b depends on a; the context is cancelled while a runs, so b must be
	// skipped and the context error reported.
	g := testGraph([2]string{"b", "a"})

	ctx, cancel := context.WithCancel(context.Background())
	rec := newOrderRecorder()
	err := g.WalkContext(ctx, func(v Vertex) error {
		rec.record(v)
		if v == "a" {
			cancel()
		}
		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if rec.visited("b") {
		t.Fatal("expected b to be skipped after context cancellation")
	}
}

func TestAcyclicGraphWalkContextComplete(t *testing.T) {
	// An un-cancelled context: WalkContext behaves exactly like Walk.
	g := testGraph([2]string{"b", "a"})

	rec := newOrderRecorder()
	err := g.WalkContext(context.Background(), func(v Vertex) error {
		rec.record(v)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rec.assertBefore(t, "a", "b")
}

func TestAcyclicGraphWalkContextAlreadyCancelled(t *testing.T) {
	g := testGraph([2]string{"b", "a"})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := g.WalkContext(ctx, func(Vertex) error {
		t.Error("no callback should run with a pre-cancelled context")
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestAcyclicGraphWalkContextCycle(t *testing.T) {
	g := testGraph([2]string{"a", "b"}, [2]string{"b", "a"})
	err := g.WalkContext(context.Background(), func(Vertex) error { return nil })
	if err == nil {
		t.Fatal("expected an error walking a cyclic graph")
	}
}

func TestGraphDotDrawCycles(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "a"},
		[2]string{"a", "c"},
	)

	dot := string(g.Dot(&DotOpts{DrawCycles: true}))
	if !strings.Contains(dot, `"a" -> "b" [color = "red"]`) {
		t.Fatalf("expected cycle edge a -> b to be red:\n%s", dot)
	}
	if !strings.Contains(dot, `"b" -> "a" [color = "red"]`) {
		t.Fatalf("expected cycle edge b -> a to be red:\n%s", dot)
	}
	if strings.Contains(dot, `"a" -> "c" [color`) {
		t.Fatalf("expected non-cycle edge a -> c to be plain:\n%s", dot)
	}
}

func TestGraphDotDrawSelfReference(t *testing.T) {
	var g Graph
	g.Add("a")
	g.Connect(BasicEdge("a", "a"))

	dot := string(g.Dot(&DotOpts{DrawCycles: true}))
	if !strings.Contains(dot, `"a" -> "a" [color = "red"]`) {
		t.Fatalf("expected self reference to be red:\n%s", dot)
	}
}

func TestGraphMermaidDrawCycles(t *testing.T) {
	g := testGraph(
		[2]string{"a", "b"},
		[2]string{"b", "a"},
		[2]string{"a", "c"},
	)

	mermaid := string(g.Mermaid(&DotOpts{DrawCycles: true}))
	// Edges in sorted order: a->b (0), a->c (1), b->a (2); links 0 and 2
	// are the cycle.
	for _, want := range []string{"linkStyle 0 stroke:red", "linkStyle 2 stroke:red"} {
		if !strings.Contains(mermaid, want) {
			t.Fatalf("expected %q in output:\n%s", want, mermaid)
		}
	}
	if strings.Contains(mermaid, "linkStyle 1") {
		t.Fatalf("expected non-cycle link to be unstyled:\n%s", mermaid)
	}
}

func TestAcyclicGraphRootMultipleMessage(t *testing.T) {
	g := testGraph([2]string{"b", "c"}, [2]string{"a", "c"})
	_, err := g.Root()
	if err == nil || !strings.Contains(err.Error(), "multiple roots: a, b") {
		t.Fatalf("expected named roots in error, got %v", err)
	}
}

func TestAcyclicGraphValidateMultipleRoots(t *testing.T) {
	g := testGraph([2]string{"a", "c"}, [2]string{"b", "c"})
	err := g.Validate()
	if err == nil || !strings.Contains(err.Error(), "multiple roots") {
		t.Fatalf("expected multiple roots error, got %v", err)
	}
}

func TestAcyclicGraphDepthFirstWalkError(t *testing.T) {
	g := testGraph([2]string{"a", "b"})

	boom := errors.New("boom")
	start := make(Set)
	start.Add("a")
	err := g.DepthFirstWalk(start, func(Vertex, int) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("expected callback error to propagate, got %v", err)
	}
}

func TestWalkerDanglingEdge(t *testing.T) {
	// Connect creates edges without adding vertices, so a graph can hold an
	// edge whose end is not a vertex. The walker must ignore it.
	var g AcyclicGraph
	g.Add("a")
	g.Connect(BasicEdge("a", "ghost")) // ghost was never added

	g.Connect(BasicEdge("ghost2", "a")) // dangling waiter end, too

	rec := newOrderRecorder()
	w := &Walker{
		Reverse:  true,
		Callback: func(v Vertex) error { rec.record(v); return nil },
	}
	w.Update(&g)
	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if !rec.visited("a") || rec.visited("ghost") || rec.visited("ghost2") {
		t.Fatalf("expected only a to run, visited %v", rec.order)
	}

	// Removing the dangling edge exercises the same guard on the removal
	// path.
	g.RemoveEdge(BasicEdge("a", "ghost"))
	w2 := &Walker{Reverse: true, Callback: func(Vertex) error { return nil }}
	w2.Update(&g)
	g.Connect(BasicEdge("a", "ghost"))
	w2.Update(&g) // both add and remove diffs hit missing-state guards
	if err := w2.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestWalkerDepsChangeTwiceMidWalk(t *testing.T) {
	// b depends on a (blocked); a second Update adds another dependency c
	// for b, retiring b's first dependency generation mid-wait. b must
	// still run only after both a and c.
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

	g.Add("c")
	g.Connect(BasicEdge("b", "c"))
	w.Update(&g)
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	rec.assertBefore(t, "a", "b")
	rec.assertBefore(t, "c", "b")
}

func TestRotateSmallestFirst(t *testing.T) {
	tests := []struct {
		in, want []string
	}{
		{[]string{"a", "b"}, []string{"a", "b"}},
		{[]string{"b", "a"}, []string{"a", "b"}},
		{[]string{"cc", "b", "aa"}, []string{"b", "aa", "cc"}}, // shortest wins
		{[]string{"c", "a", "b"}, []string{"a", "b", "c"}},     // lexical tiebreak
	}
	for _, tt := range tests {
		if got := rotateSmallestFirst(append([]string(nil), tt.in...)); !slices.Equal(got, tt.want) {
			t.Fatalf("rotate(%v): expected %v, got %v", tt.in, tt.want, got)
		}
	}
}

func TestWalkerRemoveEdgeMidWalk(t *testing.T) {
	// b depends on blocked a; removing the edge mid-walk frees b to run
	// before a completes.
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

	g.RemoveEdge(BasicEdge("b", "a"))
	w.Update(&g)

	// b no longer depends on a, so it must finish while a is still blocked.
	deadline := time.After(5 * time.Second)
	for !rec.visited("b") {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for b to run after its edge was removed")
		case <-time.After(time.Millisecond):
		}
	}
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	rec.assertBefore(t, "b", "a")
}

func TestWalkerCancelWhileWaitingForSlot(t *testing.T) {
	// With one slot held by a blocked callback, Cancel must release
	// vertices parked on the semaphore without running them.
	var g AcyclicGraph
	g.Add("x")
	g.Add("y")

	started := make(chan struct{})
	release := make(chan struct{})
	rec := newOrderRecorder()

	w := &Walker{
		Concurrency: 1,
		Reverse:     true,
		Callback: func(v Vertex) error {
			rec.record(v)
			started <- struct{}{}
			<-release
			return nil
		},
	}
	w.Update(&g)

	<-started // one of x/y holds the slot; the other parks on the semaphore
	time.Sleep(50 * time.Millisecond)
	w.Cancel()
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if len(rec.order) != 1 {
		t.Fatalf("expected exactly one vertex to run, got %v", rec.order)
	}
}

func TestWalkerRemoveWhileWaitingForSlot(t *testing.T) {
	// y parks on the semaphore while x holds it; removing y must release
	// it without running its callback.
	var g AcyclicGraph
	g.Add("x")

	started := make(chan struct{})
	release := make(chan struct{})
	rec := newOrderRecorder()

	w := &Walker{
		Concurrency: 1,
		Reverse:     true,
		Callback: func(v Vertex) error {
			rec.record(v)
			if v == "x" {
				close(started)
				<-release
			}
			return nil
		},
	}
	w.Update(&g)
	<-started // x holds the only slot

	g.Add("y")
	w.Update(&g)
	time.Sleep(50 * time.Millisecond) // let y park on the semaphore

	g.Remove("y")
	w.Update(&g)
	close(release)

	if err := w.Wait(); err != nil {
		t.Fatal(err)
	}
	if rec.visited("y") {
		t.Fatal("expected removed vertex y to be skipped")
	}
}

func TestAcyclicGraphWalkMultipleErrors(t *testing.T) {
	// Two independent failures must both be reported, in name order.
	var g AcyclicGraph
	g.Add("x")
	g.Add("y")

	err := g.Walk(func(v Vertex) error {
		return fmt.Errorf("boom-%v", v)
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "boom-x") || !strings.Contains(msg, "boom-y") {
		t.Fatalf("expected both errors reported, got %v", msg)
	}
	if strings.Index(msg, "boom-x") > strings.Index(msg, "boom-y") {
		t.Fatalf("expected errors ordered by vertex name, got %v", msg)
	}
}

func TestAcyclicGraphWalkSelfReferenceError(t *testing.T) {
	var g AcyclicGraph
	g.Add("a")
	g.Connect(BasicEdge("a", "a"))

	if err := g.Walk(func(Vertex) error { return nil }); err == nil {
		t.Fatal("expected an error walking a self-referencing graph")
	}
}
