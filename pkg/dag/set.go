// SPDX-License-Identifier: MIT

package dag

import (
	"iter"
	"maps"
)

// Hashable is an optional interface that vertices and set elements may
// implement to control the key under which they are stored. Values that do
// not implement it are keyed by their own value, which must be comparable.
type Hashable interface {
	Hashcode() any
}

// hashcode returns the key used to store v in sets and edge maps.
func hashcode(v any) any {
	if h, ok := v.(Hashable); ok {
		return h.Hashcode()
	}
	return v
}

// Set is an unordered collection of unique values, keyed by hashcode.
type Set map[any]any

// Add inserts v into the set.
func (s Set) Add(v any) {
	s[hashcode(v)] = v
}

// Delete removes v from the set if present.
func (s Set) Delete(v any) {
	delete(s, hashcode(v))
}

// Include reports whether v is in the set.
func (s Set) Include(v any) bool {
	_, ok := s[hashcode(v)]
	return ok
}

// Intersection returns a new set holding the values present in both s and
// other.
func (s Set) Intersection(other Set) Set {
	result := make(Set)
	if len(s) == 0 || len(other) == 0 {
		return result
	}

	small, large := s, other
	if len(large) < len(small) {
		small, large = large, small
	}
	for _, v := range small {
		if large.Include(v) {
			result.Add(v)
		}
	}
	return result
}

// Difference returns a new set holding the values of s that are not in
// other.
func (s Set) Difference(other Set) Set {
	if len(other) == 0 {
		return s.Copy()
	}

	result := make(Set)
	for k, v := range s {
		if _, ok := other[k]; !ok {
			result[k] = v
		}
	}
	return result
}

// Filter returns a new set holding the values of s for which cb returns
// true.
func (s Set) Filter(cb func(any) bool) Set {
	result := make(Set)
	for _, v := range s {
		if cb(v) {
			result.Add(v)
		}
	}
	return result
}

// Len returns the number of values in the set.
func (s Set) Len() int {
	return len(s)
}

// List returns a sequence over the values of the set, in no particular
// order.
func (s Set) List() iter.Seq[any] {
	return func(yield func(any) bool) {
		for _, v := range s {
			if !yield(v) {
				return
			}
		}
	}
}

// Copy returns a shallow copy of the set.
func (s Set) Copy() Set {
	return maps.Clone(s)
}
