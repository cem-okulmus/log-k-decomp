package main

import (
	"reflect"
	"sync"

	"github.com/cem-okulmus/BalancedGo/v2/lib"
)

// resultCache stores which subproblems were already solved, and which are known to have no solution.
//
// Whether a component can be decomposed depends only on the component itself and on its interface,
// i.e. the vertices it shares with the separator above it. The separator is thus not part of the key,
// and a result can be reused below any other separator with the same interface. This relies on the
// width and the allowed edges being the same for the entire search.
//
// Copies of a resultCache share their contents once Init was called.
type resultCache struct {
	results *results
}

type results struct {
	mux    sync.RWMutex
	solved map[subproblem]lib.Node // uses leafKey
	failed map[subproblem]struct{} // uses key
}

// subproblem identifies a component and its interface, using two independent hashes.
type subproblem [2]uint64

// Init needs to be called to initialise the cache. It keeps any existing results.
func (c *resultCache) Init() {
	if c.results == nil {
		c.results = &results{}
		c.Reset()
	}
}

// Reset throws out all results. Needed if the graph or the width changes.
func (c *resultCache) Reset() {
	if c.results == nil {
		return
	}
	c.results.mux.Lock()
	defer c.results.mux.Unlock()

	c.results.solved = make(map[subproblem]lib.Node)
	c.results.failed = make(map[subproblem]struct{})
}

// trivial subproblems are solved faster than they are looked up
func trivial(H lib.Graph, K int) bool {
	return H.Edges.Len() <= K && len(H.Special) == 0
}

// solve returns the cached result for H with interface conn, or else calls search and stores its result.
func (c *resultCache) solve(s subtreeVertices, K int, H lib.Graph, conn []int, search func() lib.Decomp) lib.Decomp {
	if trivial(H, K) {
		return search()
	}

	key, leafKey := s.subproblem(H, conn)
	c.results.mux.RLock()
	root, solved := c.results.solved[leafKey]
	_, failed := c.results.failed[key]
	c.results.mux.RUnlock()

	if solved {
		return lib.Decomp{Graph: H, Root: copyTree(root)}
	}
	if failed {
		return lib.Decomp{}
	}

	decomp := search()

	c.results.mux.Lock()
	defer c.results.mux.Unlock()
	if reflect.DeepEqual(decomp, lib.Decomp{}) {
		c.results.failed[key] = struct{}{}
	} else {
		c.results.solved[leafKey] = copyTree(decomp.Root)
	}
	return decomp
}

// failures returns the components that are known to have no solution below a node with the given bag.
func (c *resultCache) failures(s subtreeVertices, K int, comps []lib.Graph, bag []int) []lib.Graph {
	c.results.mux.RLock()
	defer c.results.mux.RUnlock()

	if len(c.results.failed) == 0 {
		return nil
	}
	var output []lib.Graph
	for i := range comps {
		if trivial(comps[i], K) {
			continue
		}
		key, _ := s.subproblem(comps[i], lib.Inter(comps[i].Vertices(), bag))
		if _, ok := c.results.failed[key]; ok {
			output = append(output, comps[i])
		}
	}
	return output
}

// copyTree is needed as replaceLeaf changes a tree in place.
func copyTree(n lib.Node) lib.Node {
	if len(n.Children) > 0 {
		children := make([]lib.Node, len(n.Children))
		for i := range n.Children {
			children[i] = copyTree(n.Children[i])
		}
		n.Children = children
	}
	return n
}

// subproblem computes the keys for H with interface conn. Special edges count with all vertices of the
// subtree they represent, as these decide which covers are allowed. A solution also contains the leaves
// to be replaced later, so leafKey, used for solutions, includes their names. For failures these don't
// matter. Edges have unique names, so their vertices are not needed.
func (s subtreeVertices) subproblem(H lib.Graph, conn []int) (key, leafKey subproblem) {
	var edges, special, leaves setHash
	for _, e := range H.Edges.Slice() {
		edges.add(uint64(e.Name))
	}
	for _, sp := range H.Special {
		leaf := combine(hashSet(sp.Vertices()), hashSet(s.verticesOf(sp)))
		special.add(leaf[0])
		leaves.add(leaf[1] ^ mix(uint64(sp.Slice()[0].Name)))
	}
	key = combine(edges, special, hashSet(conn))
	return key, combine(setHash(key), leaves)
}

// setHash is a hash of a set of numbers, which does not depend on their order.
type setHash [2]uint64

func (h *setHash) add(x uint64) {
	h[0] += mix(x)
	h[1] += mix(^x)
}

func hashSet(set []int) (h setHash) {
	for _, x := range set {
		h.add(uint64(x))
	}
	return h
}

// combine hashes a sequence of sets, where the order does matter.
func combine(sets ...setHash) subproblem {
	output := subproblem{1, 2}
	for _, h := range sets {
		output[0] = mix(output[0] ^ h[0])
		output[1] = mix(output[1] ^ h[1])
	}
	return output
}

// mix is the finaliser of the splitmix64 generator
func mix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
