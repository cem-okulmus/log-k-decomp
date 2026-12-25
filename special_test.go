package main

import (
	"io/ioutil"
	"runtime"
	"testing"

	algo "github.com/cem-okulmus/BalancedGo/algorithms"
	"github.com/cem-okulmus/BalancedGo/lib"
)

func instance(t *testing.T, name string) lib.Graph {
	t.Helper()
	data, err := ioutil.ReadFile("testdata/" + name + ".hg")
	if err != nil {
		t.Fatal(err)
	}
	graph, _ := lib.GetGraph(string(data))
	return graph
}

func checkHD(t *testing.T, graph lib.Graph, d lib.Decomp, width int) {
	t.Helper()
	if !d.Correct(graph) || !specialCondition(d.Root) || d.CheckWidth() != width {
		t.Fatalf("expected a valid width-%d HD, got %v", width, d)
	}
}

func TestRootAndHinge(t *testing.T) {
	hybrid := &LogKHybrid{BalFactor: 2, Size: 300}
	hybrid.Predicate = hybrid.ETimesKDivAvgEdgePred
	for _, solver := range []algo.Algorithm{&LogKDecomp{BalFactor: 2}, hybrid} {
		t.Run(solver.Name(), func(t *testing.T) {
			// A balanced separator can work below a parent even if it
			// covers the interface and fails as the root.
			root := instance(t, "root")
			solver.SetWidth(2)
			checkHD(t, root, solve(solver, root, nil), 2)

			// The two pieces each have width 2. Rerooting to join them
			// at w makes a guard hide z1 or z2 above its occurrence.
			graph := instance(t, "hinge")
			hinges := lib.GetHingeTree(graph)
			if d := solve(solver, graph, &hinges); d.Root.Cover.Len() != 0 {
				t.Fatalf("unexpected width-2 result: %v", d)
			}
			solver.SetWidth(3)
			checkHD(t, graph, solve(solver, graph, &hinges), 3)
		})
	}
}

func TestSiblingGuard(t *testing.T) {
	// Try {e2,e8,e9} first. Cutting off its component hides z, but
	// e1(x0,x1,x2,z) is still needed in the sibling with w.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	graph := instance(t, "siblings")
	solver := LogKHybrid{Graph: graph, K: 3, BalFactor: 2, Size: 300}
	solver.Predicate = solver.ETimesKDivAvgEdgePred
	checkHD(t, graph, solver.FindDecomp(), 3)
}

func TestHiddenVertex(t *testing.T) {
	// The only width-2 cover of {w,a,b,u,v} uses abz. It is legal
	// precisely when z does not occur below the special leaf.
	g, p := lib.GetGraph("wuv(w,u,v), wa(w,a), wb(w,b), av(a,v), bu(b,u), abz(a,b,z).")
	v := p.Encoding
	bag := []int{v["a"], v["b"], v["u"], v["v"]}
	leaf := lib.NewEdges([]lib.Edge{{Name: -1, Vertices: bag}})
	h := lib.Graph{Edges: g.GetSubset([]int{0, 1, 2, 3, 4}), Special: []lib.Edges{leaf}}
	conn := []int{v["w"]}
	for _, det := range []bool{false, true} {
		search := logKSearch{LogKDecomp: &LogKDecomp{Graph: g, K: 2, BalFactor: 2}}
		hidden := subtreeVertices{append(bag, v["z"])}
		if d := search.solve(h, conn, hidden, det); d.Root.Cover.Len() != 0 {
			t.Fatalf("accepted a guard hiding z (DetK=%v)", det)
		}
		if d := search.solve(h, conn, subtreeVertices{bag}, det); d.Root.Cover.Len() == 0 {
			t.Fatalf("reused a failure with a different subtree (DetK=%v)", det)
		}
	}
}

func TestNestedCuts(t *testing.T) {
	// Two leaves with the same bag can stand for different subtrees.
	bag := []int{1}
	low := lib.Graph{Edges: lib.NewEdges([]lib.Edge{{Name: 1, Vertices: []int{1, 2}}})}
	var subtrees subtreeVertices
	first, subtrees, _ := subtrees.cut([]lib.Graph{low}, nil, 0, bag)
	second, subtrees, id := subtrees.cut([]lib.Graph{first}, nil, 0, bag)
	if subtrees.allows(second, []int{1, 2}, bag) {
		t.Fatal("lost vertex 2 at the second cut")
	}

	tree := lib.Node{Children: []lib.Node{
		{Bag: bag, Cover: first.Special[0]},
		{Bag: bag, Cover: second.Special[0]},
	}}
	if !replaceLeaf(&tree, id, lib.Node{Bag: bag, Cover: low.Edges}) ||
		tree.Children[1].Cover.Slice()[0].Name != 1 {
		t.Fatal("replaced the wrong special leaf")
	}
}
