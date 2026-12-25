package main

import "github.com/cem-okulmus/BalancedGo/lib"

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

func (s subtreeVertices) expanded(H lib.Graph) []int {
	vertices := append([]int(nil), H.Vertices()...)
	for _, sp := range H.Special {
		vertices = append(vertices, s.verticesOf(sp)...)
	}
	return lib.RemoveDuplicates(vertices)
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

func (s subtreeVertices) cut(comps []lib.Graph, isolated []lib.Edge, low int, bag []int) (lib.Graph, subtreeVertices, int) {
	edges := isolated
	var special []lib.Edges
	for i, comp := range comps {
		if i != low {
			edges = append(edges, comp.Edges.Slice()...)
			special = append(special, comp.Special...)
		}
	}
	// The recursive calls run concurrently. Extend a private copy.
	expanded := append(subtreeVertices(nil), s...)
	expanded = append(expanded, s.expanded(comps[low]))
	id := -len(expanded)
	leaf := lib.NewEdges([]lib.Edge{{Name: id, Vertices: bag}})
	return lib.Graph{Edges: lib.NewEdges(edges), Special: append(special, leaf)}, expanded, id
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
