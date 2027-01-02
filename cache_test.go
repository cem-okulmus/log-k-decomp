package main

import (
	"reflect"
	"testing"

	"github.com/cem-okulmus/BalancedGo/v2/lib"
)

func TestSubproblem(t *testing.T) {
	e1, e2 := lib.Edge{Name: 1, Vertices: []int{11, 12}}, lib.Edge{Name: 2, Vertices: []int{12, 13}}
	graph := func(leaf int, edges ...lib.Edge) lib.Graph {
		return lib.Graph{Edges: lib.NewEdges(edges),
			Special: []lib.Edges{lib.NewEdges([]lib.Edge{{Name: leaf, Vertices: []int{11, 13}}})}}
	}
	// two leaves with the same bag and the same hidden vertex
	s := subtreeVertices{{11, 13, 14}, {11, 13, 14}}
	key, leafKey := s.subproblem(graph(-1, e1, e2), []int{11, 12})

	if k, l := s.subproblem(graph(-1, e2, e1), []int{12, 11}); k != key || l != leafKey {
		t.Error("the keys depend on the order")
	}
	// A solution contains the leaf, so it can't be used for another one. A failure can.
	if k, l := s.subproblem(graph(-2, e1, e2), []int{11, 12}); k != key || l == leafKey {
		t.Error("only the key for solutions should depend on the leaf")
	}

	for _, c := range []struct {
		name string
		s    subtreeVertices
		H    lib.Graph
		conn []int
	}{
		{"interface", s, graph(-1, e1, e2), []int{11}},
		{"edges", s, graph(-1, e1), []int{11, 12}},
		{"special edges", s, lib.Graph{Edges: lib.NewEdges([]lib.Edge{e1, e2})}, []int{11, 12}},
		// a hidden vertex can rule out a cover
		{"hidden vertices", subtreeVertices{{11, 13, 15}}, graph(-1, e1, e2), []int{11, 12}},
	} {
		if k, l := c.s.subproblem(c.H, c.conn); k == key || l == leafKey {
			t.Errorf("a key ignores a change of the %s", c.name)
		}
	}
}

func TestResultCache(t *testing.T) {
	g, _ := lib.GetGraph("a(x,y), b(y,z), c(z,x).")
	leaf := lib.NewEdges([]lib.Edge{{Name: -1, Vertices: []int{1}}})
	solution := lib.Decomp{Graph: g, Root: lib.Node{Bag: g.Vertices(), Cover: g.Edges, Children: []lib.Node{{Bag: []int{1}, Cover: leaf}}}}

	var c resultCache
	c.Init()
	calls := 0
	solve := func(conn []int, d lib.Decomp) lib.Decomp {
		return c.solve(nil, 1, g, conn, func() lib.Decomp { calls++; return d })
	}
	conn := g.Vertices()[:1]
	failing := g.Vertices()[:2]

	// Neither the returned trees nor the original may share nodes with the cache.
	for i := 0; i < 3; i++ {
		d := solve(conn, solution)
		if len(d.Root.Children) != 1 || !replaceLeaf(&d.Root, -1, lib.Node{Bag: []int{2}, Cover: g.Edges}) {
			t.Fatalf("round %v: the leaf was already replaced in %v", i, d)
		}
	}
	if calls != 1 {
		t.Errorf("solved %v times instead of once", calls)
	}

	if len(c.failures(nil, 1, []lib.Graph{g}, failing)) != 0 {
		t.Error("failure known in advance")
	}
	solve(failing, lib.Decomp{})
	if d := solve(failing, solution); !reflect.DeepEqual(d, lib.Decomp{}) || calls != 2 {
		t.Error("the failure was not cached")
	}
	if len(c.failures(nil, 1, []lib.Graph{g}, failing)) != 1 || len(c.failures(nil, 1, []lib.Graph{g}, conn)) != 0 {
		t.Error("wrong failures")
	}

	shared := c
	shared.Reset()
	if solve(failing, solution); calls != 3 {
		t.Error("the copy does not share its contents")
	}
}
