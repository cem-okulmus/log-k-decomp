package main

import (
	"log"
	"reflect"

	"github.com/cem-okulmus/BalancedGo/lib"
	"github.com/cem-okulmus/disjoint"
)

// DetKDecomp computes for a graph and some width K a HD of width K if it exists
type DetKDecomp struct {
	K         int
	Graph     lib.Graph
	BalFactor int
	SubEdge   bool
	failed    map[string]bool
	subtrees  subtreeVertices
}

// SetWidth sets the current width parameter of the algorithm
func (d *DetKDecomp) SetWidth(K int) {
	d.K = K
}

func (d *DetKDecomp) findHD(currentGraph lib.Graph) lib.Decomp {
	d.failed = make(map[string]bool)
	return d.findDecomp(currentGraph, []int{}, 0)
}

// FindDecomp finds a decomp
func (d *DetKDecomp) FindDecomp() lib.Decomp {
	return d.findHD(d.Graph)
}

// Name returns the name of the algorithm
func (d *DetKDecomp) Name() string {
	if d.SubEdge {
		return "DetK with local BIP"
	}
	return "DetK"
}

// FindDecompGraph finds a decomp, for an explicit graph
func (d *DetKDecomp) FindDecompGraph(G lib.Graph) lib.Decomp {
	return d.findHD(G)
}

func connectingSep(sep []int, conn []int, comp []int) bool {
	if !lib.Subset(conn, sep) {
		return false
	}

	if len(lib.Inter(sep, comp)) == 0 {
		return false
	}

	return true
}

func (d *DetKDecomp) findDecomp(H lib.Graph, oldSep []int, recDepth int) lib.Decomp {
	recDepth = recDepth + 1 // increase the recursive depth

	if result, done := baseCase(H, d.K); done {
		return result
	}
	verticesCurrent := H.Vertices()
	conn := lib.Inter(oldSep, verticesCurrent)
	key := stateKey(H, conn, d.subtrees)
	if d.failed[key] {
		return lib.Decomp{}
	}
	compVertices := lib.Diff(verticesCurrent, oldSep)
	bound := lib.FilterVertices(d.Graph.Edges, conn)
	// DetK chooses the root of H. Only the special leaves still in H
	// can rule out a guard that covers a vertex below a cut.
	if len(H.Special) > 0 {
		var guards []lib.Edge
		for _, edge := range bound.Slice() {
			if d.subtrees.allows(H, edge.Vertices, verticesCurrent) {
				guards = append(guards, edge)
			}
		}
		bound = lib.NewEdges(guards)
	}

	// log.Printf("\n\nD Current oldSep: %v, Conn: %v\n", lib.PrintVertices(oldSep), lib.PrintVertices(conn))
	// log.Printf("D Current SubGraph: %v ( %v hash) \n", H, H.Edges.Hash())
	// log.Printf("D Current SubGraph: %v ( %v edges) (hash: %v )\n", H, H.Edges.Len(), H.Edges.Hash())
	// log.Println("D Hedges ", H)
	// log.Println("D Comp Vertices: ", lib.PrintVertices(compVertices))

	gen := lib.NewCover(d.K, conn, bound, H.Edges.Vertices())
	var Vertices = make(map[int]*disjoint.Element)

OUTER:
	for gen.HasNext {
		out := gen.NextSubset()

		if out == -1 {
			if gen.HasNext {
				log.Panicln(" -1 but hasNext not false!")
			}
			continue
		}

		var sep lib.Edges
		sep = lib.GetSubset(bound, gen.Subset)

		// if !Subset(conn, sep.Vertices()) {
		//  log.Panicln("Cover messed up! 137")
		// }
		// log.Println("Next Cover ", sep)

		addEdges := false

		//check if sep "makes some progress" into separating H

		if len(lib.Inter(sep.Vertices(), compVertices)) == 0 {
			addEdges = true
		}

		if !addEdges || d.K-sep.Len() > 0 {
			iAdd := 0

		addingEdges:
			for !addEdges || iAdd < H.Edges.Len() {
				var sepActual lib.Edges

				if addEdges {
					sepActual = lib.NewEdges(append(sep.Slice(), H.Edges.Slice()[iAdd]))
				} else {
					sepActual = sep
				}

				// sepActualOrigin := sepActual
				var sepSub *lib.SepSub
				var sepConst []lib.Edge
				var sepChanging []lib.Edge
				if d.SubEdge {
					for i, v := range gen.Subset {
						if gen.InComp[v] {
							sepChanging = append(sepChanging, sep.Slice()[i])
						} else {
							sepConst = append(sepConst, sep.Slice()[i])
						}
					}
					if addEdges {
						sepChanging = append(sepChanging, H.Edges.Slice()[iAdd])
					}
				}

			subEdges:
				for true {

					// log.Println("Sep chosen ", sepActual, " out ", out)
					comps, _, _ := H.GetComponents(sepActual, Vertices)

					var subtrees []lib.Node
					bag := lib.Inter(sepActual.Vertices(), verticesCurrent)

					for i := range comps {
						decomp := d.findDecomp(comps[i], bag, recDepth)
						if reflect.DeepEqual(decomp, lib.Decomp{}) {

							if d.SubEdge {
								if sepSub == nil {
									sepSub = lib.GetSepSub(d.Graph.Edges, lib.NewEdges(sepChanging), d.K)
								}

								nextBalsepFound := false

								for !nextBalsepFound {
									if sepSub.HasNext() {
										sepActual = sepSub.GetCurrent()
										sepActual = lib.NewEdges(append(sepActual.Slice(), sepConst...))
										if connectingSep(sepActual.Vertices(), conn, compVertices) {
											nextBalsepFound = true
										}
									} else {
										// log.Printf("No SubSep found for %v  \n", Graph{Edges: sepActualOrigin})
										if addEdges {
											iAdd++
											continue addingEdges
										} else {
											continue OUTER
										}
									}
								}
								// log.Printf("Sub Sep chosen: %vof %v \n", lib.Graph{Edges: sepActual},
								// 	lib.Graph{Edges: sepActualOrigin})
								continue subEdges
							}

							if addEdges {
								iAdd++
								continue addingEdges
							} else {
								continue OUTER
							}
						}
						// log.Printf("Produced Decomp: %v\n", decomp)
						subtrees = append(subtrees, decomp.Root)
					}

					return lib.Decomp{Graph: H, Root: lib.Node{Bag: bag, Cover: sepActual, Children: subtrees}}
				}
			}
		}
	}

	d.failed[key] = true
	return lib.Decomp{} // Reject if no separator could be found
}
