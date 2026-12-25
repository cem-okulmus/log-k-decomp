package main

import (
	"runtime"
	"sync"

	"github.com/cem-okulmus/BalancedGo/lib"
	"github.com/cem-okulmus/disjoint"
)

func (l *logKSearch) separators(H *lib.Graph, allowed *lib.Edges) lib.Search {
	gen := lib.SplitCombin(allowed.Len(), l.K, runtime.GOMAXPROCS(-1), false)
	if l.Generator != nil {
		return l.Generator.GetSearch(H, allowed, l.BalFactor, gen)
	}
	return &separatorSearch{lib.ParallelSearch{
		H: H, Edges: allowed, BalFactor: l.BalFactor, Generators: gen,
	}}
}

type separatorSearch struct{ lib.ParallelSearch }

// Backtracking can visit many separators. BalancedGo v1.7.0 leaves a
// waiter blocked for every successful FindNext. Join the workers here and
// only advance the iterator whose result we actually use.
func (s *separatorSearch) FindNext(pred lib.Predicate) {
	found := make(chan []int, 1)
	var wg sync.WaitGroup
	for _, gen := range s.Generators {
		wg.Add(1)
		go func(gen lib.Generator) {
			defer wg.Done()
			vertices := make(map[int]*disjoint.Element)
			for len(found) == 0 && gen.HasNext() {
				indices := gen.GetNext()
				sep := lib.GetSubset(*s.Edges, indices)
				if pred.Check(s.H, &sep, s.BalFactor, vertices) {
					select {
					case found <- indices:
						gen.Confirm()
					default:
					}
					return
				}
				gen.Confirm()
			}
		}(gen)
	}
	wg.Wait()
	close(found)
	var ok bool
	s.Result, ok = <-found
	s.ExhaustedSearch = !ok
}

// The cover must use a current edge. Its vertex set can still coincide
// with that of a special edge, which must be kept as a separate leaf.
type childCheck struct{}

func (childCheck) Check(H *lib.Graph, sep *lib.Edges, factor int, vertices map[int]*disjoint.Element) bool {
	if !hasCurrentEdge(*sep, H.Edges) {
		return false
	}
	comps, _, _ := H.GetComponents(*sep, vertices)
	for _, comp := range comps {
		if comp.Len() > H.Len()*(factor-1)/factor {
			return false
		}
	}
	return true
}
