package main

import (
	"github.com/cem-okulmus/BalancedGo/lib"
	"github.com/cem-okulmus/disjoint"
)

// A special edge exposes only the bag at the root of a cut-off subtree.
// Keep all vertices of that subtree for the special condition. Negative edge
// names identify the individual leaves, even when two bags are equal.
type subtreeVertices [][]int

func (s subtreeVertices) verticesOf(sp lib.Edges) []int {
	id := sp.Slice()[0].Name
	if id >= 0 {
		return sp.Vertices()
	}
	return s[-id-1]
}

// The bag already contains every visible vertex of the cover. Check the
// vertices that will reappear when the special leaves below it are expanded.
func (s subtreeVertices) allows(H lib.Graph, cover, bag []int) bool {
	for _, sp := range H.Special {
		if !lib.Subset(lib.Inter(cover, s.verticesOf(sp)), bag) {
			return false
		}
	}
	return true
}

func (s subtreeVertices) cut(low lib.Graph, bag []int) (subtreeVertices, lib.Edges) {
	vertices := append([]int(nil), low.Vertices()...)
	for _, sp := range low.Special {
		vertices = append(vertices, s.verticesOf(sp)...)
	}
	expanded := make(subtreeVertices, len(s)+1)
	copy(expanded, s)
	expanded[len(s)] = lib.RemoveDuplicates(vertices)
	leaf := lib.NewEdges([]lib.Edge{{Name: -len(expanded), Vertices: bag}})
	return expanded, leaf
}

func replaceLeaf(n *lib.Node, id int, subtree lib.Node) bool {
	if len(n.Children) == 0 && n.Cover.Len() == 1 && n.Cover.Slice()[0].Name == id {
		*n = subtree
		return true
	}
	for i := range n.Children {
		if replaceLeaf(&n.Children[i], id, subtree) {
			return true
		}
	}
	return false
}

// BalancedGo's Correct reports violations of the special condition as a
// warning only. Check it on the final tree, including any rerooted hinges.
func specialCondition(n lib.Node) bool {
	if !lib.Subset(lib.Inter(n.Cover.Vertices(), n.Vertices()), n.Bag) {
		return false
	}
	for _, child := range n.Children {
		if !specialCondition(child) {
			return false
		}
	}
	return true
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
