package lib

import (
	"github.com/cem-okulmus/BalancedGo/lib"
	"github.com/cem-okulmus/disjoint"
)

// ParentCheck looks a separator that could function as the direct ancestor (or "parent")
// of some child node in the GHD, where the connecting vertices "Conn" are explicitly provided
type ParentCheck struct {
	Conn  []int
	Child []int

	// Failed holds components of the current graph w.r.t. Child that are known to have no
	// decomposition below it. If the component below a parent contains one of them, it is
	// again a component below Child, with the same interface, so that parent must fail too.
	Failed []lib.Graph
}

// contains checks if all edges and special edges of small also occur in big. Edges are compared
// by name, as both need to be subgraphs of the same graph.
func contains(big, small lib.Graph) bool {
	if small.Len() > big.Len() {
		return false
	}

	names := make(map[int]bool, big.Len())
	for _, e := range big.Edges.Slice() {
		names[e.Name] = true
	}
	for _, sp := range big.Special {
		names[sp.Slice()[0].Name] = true
	}

	for _, e := range small.Edges.Slice() {
		if !names[e.Name] {
			return false
		}
	}
	for _, sp := range small.Special {
		if !names[sp.Slice()[0].Name] {
			return false
		}
	}

	return true
}

// Check performs the needed computation to ensure whether sep is a good parent
func (p ParentCheck) Check(H *lib.Graph, sep *lib.Edges, balFactor int, Vertices map[int]*disjoint.Element) bool {

	//balancedness condition
	comps, _, _ := H.GetComponents(*sep, Vertices)

	foundCompLow := false
	var compLow lib.Graph

	balancednessLimit := (((H.Len()) * (balFactor - 1)) / balFactor)

	for i := range comps {
		if comps[i].Len() > balancednessLimit {
			foundCompLow = true
			compLow = comps[i]
		}
	}

	if !foundCompLow {
		return false // a bad parent :(
	}

	vertCompLow := compLow.Vertices()
	childχ := lib.Inter(p.Child, vertCompLow)

	if !lib.Subset(lib.Inter(vertCompLow, p.Conn), sep.Vertices()) {
		return false // also a bad parent :(
	}

	// Connectivity check
	if !lib.Subset(lib.Inter(vertCompLow, sep.Vertices()), childχ) {
		return false // again a bad parent :( Calling child services ...
	}

	for i := range p.Failed {
		if contains(compLow, p.Failed[i]) {
			return false // the child already failed on this component
		}
	}

	return true // found a good parent :)
}
