// SPDX-License-Identifier: MIT

// Package dag implements a directed graph, a directed acyclic graph (DAG),
// and a parallel dependency-ordered walker. Its API is modeled on the dag
// package used internally by HashiCorp Terraform, but this is an independent
// implementation with no Terraform dependencies: walk callbacks return plain
// errors instead of Terraform diagnostics.
//
// # Vertices and edges
//
// A Vertex may be any value. Vertices are deduplicated by their hashcode: a
// value that implements Hashable is keyed by its Hashcode(), any other value
// is keyed by itself and must therefore be comparable.
//
// An edge created with BasicEdge(source, target) points from source to
// target. By convention the source depends on the target: in
// AcyclicGraph.Walk the target is visited before the source.
//
// # Walking
//
// AcyclicGraph.Walk visits every vertex in parallel where possible, only
// visiting a vertex once everything it depends on has completed. If a
// vertex's callback returns an error, vertices that depend on it are skipped
// (unless they implement TolerantVertex) and Walk returns the joined errors.
// The lower-level Walker additionally supports updating the graph while a
// walk is in progress.
package dag
