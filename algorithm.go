package main

// Parallel Algorithm for computing HD with log-depth recursion depth

import (
	"fmt"
	"sort"
	"sync"

	"github.com/cem-okulmus/BalancedGo/lib"
	"github.com/cem-okulmus/disjoint"
	logk "github.com/cem-okulmus/log-k-decomp/lib"
)

// LogKDecomp implements a parallel log-depth HD algorithm
type LogKDecomp struct {
	Graph     lib.Graph
	K         int
	hybrid    HybridPredicate
	BalFactor int
	Generator lib.SearchGenerator
}

// SetGenerator defines the type of Search to use
func (l *LogKDecomp) SetGenerator(Gen lib.SearchGenerator) {
	l.Generator = Gen
}

// SetWidth sets the current width parameter of the algorithm
func (l *LogKDecomp) SetWidth(K int) {
	l.K = K
}

// Name returns the name of the algorithm
func (l *LogKDecomp) Name() string {
	return "LogKDecomp"
}

// FindDecomp finds a decomp
func (l *LogKDecomp) FindDecomp() lib.Decomp {
	search := logKSearch{LogKDecomp: l}
	return search.solve(l.Graph, nil, nil, false)
}

// FindDecompGraph finds a decomp, for an explicit graph
func (l *LogKDecomp) FindDecompGraph(Graph lib.Graph) lib.Decomp {
	l.Graph = Graph
	return l.FindDecomp()
}

// Failures are local to one input graph and width. A separator and a
// component alone do not identify a subproblem after a subtree is cut off.
type logKSearch struct {
	*LogKDecomp
	failed sync.Map
}

func stateKey(H lib.Graph, conn []int, subtrees subtreeVertices) string {
	names := make([]int, 0, H.Edges.Len())
	for _, e := range H.Edges.Slice() {
		names = append(names, e.Name)
	}
	sort.Ints(names)
	special := make([][]int, 0, 2*len(H.Special))
	for _, sp := range H.Special {
		special = append(special, sp.Vertices(), subtrees.verticesOf(sp))
	}
	return fmt.Sprint(names, conn, special)
}

func baseCase(H lib.Graph, k int) (lib.Decomp, bool) {
	if H.Edges.Len() <= k && len(H.Special) == 0 {
		return lib.Decomp{Graph: H, Root: lib.Node{Bag: H.Vertices(), Cover: H.Edges}}, true
	}
	if H.Edges.Len() == 0 {
		if len(H.Special) == 1 {
			sp := H.Special[0]
			return lib.Decomp{Graph: H, Root: lib.Node{Bag: sp.Vertices(), Cover: sp}}, true
		}
		return lib.Decomp{}, true
	}
	return lib.Decomp{}, false
}

func (l *logKSearch) solve(H lib.Graph, conn []int, subtrees subtreeVertices, useDetK bool) lib.Decomp {
	if result, done := baseCase(H, l.K); done {
		return result
	}
	key := stateKey(H, conn, subtrees)
	if _, failed := l.failed.Load(key); failed {
		return lib.Decomp{}
	}
	var result lib.Decomp
	if useDetK {
		det := DetKDecomp{Graph: l.Graph, K: l.K, BalFactor: l.BalFactor, subtrees: subtrees}
		det.failed = make(map[string]bool)
		result = det.findDecomp(H, conn, 0)
	} else {
		result = l.findDecomp(H, conn, subtrees)
	}
	if result.Root.Cover.Len() == 0 {
		l.failed.Store(key, true)
	}
	return result
}

// A guard can come from anywhere in the input graph, but at least one
// edge of each label must still be in the current problem.
func hasCurrentEdge(label, current lib.Edges) bool {
	for _, e := range label.Slice() {
		for _, f := range current.Slice() {
			if e.Name == f.Name {
				return true
			}
		}
	}
	return false
}

func (l *logKSearch) findDecomp(H lib.Graph, conn []int, subtrees subtreeVertices) lib.Decomp {
	vertices := make(map[int]*disjoint.Element)
	allowed := lib.FilterVertices(l.Graph.Edges, H.Vertices())
	useDetK := l.hybrid != nil && l.hybrid(H, l.K)
	children := l.separators(&H, &allowed)
	pred := childCheck{}
	for children.FindNext(pred); !children.SearchEnded(); children.FindNext(pred) {
		childλ := lib.GetSubset(allowed, children.GetResult())

		// If the child fails as a root, still try it below a parent.
		childχ := lib.Inter(childλ.Vertices(), H.Vertices())
		if lib.Subset(conn, childχ) && subtrees.allows(H, childλ.Vertices(), childχ) {
			comps, _, _ := H.GetComponents(childλ, vertices)
			if root, ok := l.solveChildren(comps, childλ, childχ, subtrees, useDetK); ok {
				return lib.Decomp{Graph: H, Root: root}
			}
		}

		allowedParent := lib.FilterVertices(allowed, childλ.Vertices())
		parents := l.separators(&H, &allowedParent)
		predPar := logk.ParentCheck{Conn: conn, Child: childλ.Vertices()}
		for parents.FindNext(predPar); !parents.SearchEnded(); parents.FindNext(predPar) {
			parentλ := lib.GetSubset(allowedParent, parents.GetResult())
			if !hasCurrentEdge(parentλ, H.Edges) {
				continue
			}
			comps, _, isolated := H.GetComponents(parentλ, vertices)
			limit := H.Len() * (l.BalFactor - 1) / l.BalFactor
			for i, low := range comps {
				if low.Len() <= limit || !hasCurrentEdge(childλ, low.Edges) {
					continue
				}
				bag := lib.Inter(childλ.Vertices(), low.Vertices())
				if !subtrees.allows(low, childλ.Vertices(), bag) {
					continue
				}

				// Replace just this component by its root bag. Solve above
				// and below the cut in parallel, with the original guard set.
				upper, expanded, id := subtrees.cut(comps, isolated, i, bag)
				lower, _, _ := low.GetComponents(childλ, vertices)
				above := make(chan lib.Decomp, 1)
				go func() {
					above <- l.solve(upper, conn, expanded, useDetK)
				}()
				below, ok := l.solveChildren(lower, childλ, bag, subtrees, useDetK)
				result := <-above
				if ok && replaceLeaf(&result.Root, id, below) {
					return lib.Decomp{Graph: H, Root: result.Root}
				}
			}
		}
	}
	return lib.Decomp{}
}

func (l *logKSearch) solveChildren(comps []lib.Graph, cover lib.Edges, bag []int, subtrees subtreeVertices, useDetK bool) (lib.Node, bool) {
	children := make([]lib.Node, len(comps))
	var wg sync.WaitGroup
	for i := range comps {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			conn := lib.Inter(comps[i].Vertices(), bag)
			children[i] = l.solve(comps[i], conn, subtrees, useDetK).Root
		}(i)
	}
	wg.Wait()
	for _, child := range children {
		if child.Cover.Len() == 0 {
			return lib.Node{}, false
		}
	}
	return lib.Node{Bag: bag, Cover: cover, Children: children}, true
}
