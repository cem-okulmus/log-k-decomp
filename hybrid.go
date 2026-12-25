package main

// Hybrid algorithm of log-k-decomp and det-k-decomp.

import "github.com/cem-okulmus/BalancedGo/lib"

// HybridPredicate is used to determine when to switch from LogKDecomp to using DetKDecomp
type HybridPredicate = func(H lib.Graph, K int) bool

// LogKHybrid implements a hybridised algorithm, using LogKDecomp and DetKDecomp in tandem
type LogKHybrid struct {
	Graph     lib.Graph
	K         int
	BalFactor int
	Predicate HybridPredicate // used to determine when to switch to DetK
	Size      int
	Generator lib.SearchGenerator
}

// SetGenerator defines the type of Search to use
func (l *LogKHybrid) SetGenerator(Gen lib.SearchGenerator) {
	l.Generator = Gen
}

// OneRoundPred will match the behaviour of BalDetK, with Depth 1
func (l *LogKHybrid) OneRoundPred(H lib.Graph, K int) bool {

	// log.Println("One Round Predicate")

	return true
}

// NumberEdgesPred checks the number of edges of the subgraph
func (l *LogKHybrid) NumberEdgesPred(H lib.Graph, K int) bool {

	output := H.Edges.Len() < l.Size

	if output {
		// log.Println("Predicate NumberEdgesPred")
		// log.Println("Current Graph: ", H.Edges.Len(), " Edges / ", l.Size)
	}

	return output
}

// SumEdgesPred checks the sum over all edges of the subgraph
func (l *LogKHybrid) SumEdgesPred(H lib.Graph, K int) bool {
	count := 0

	for i := range H.Edges.Slice() {
		count = count + len(H.Edges.Slice()[i].Vertices)
	}

	output := count < l.Size

	if output {
		// log.Println("Predicate SumEdgesPred")
		// log.Println("Current Graph: ", count, " Sum of Edges / ", l.Size)
	}

	return output

}

// ETimesKDivAvgEdgePred checks a complex formula over the subgraph and used K
func (l *LogKHybrid) ETimesKDivAvgEdgePred(H lib.Graph, K int) bool {

	count := 0

	for i := range H.Edges.Slice() {
		count = count + len(H.Edges.Slice()[i].Vertices)
	}

	avgEdgeSize := count / H.Edges.Len()

	output := ((H.Edges.Len() * l.K) / avgEdgeSize) < l.Size

	if output {
		// log.Println("Predicate ETimesKDivAvgEdgePred")
		// log.Println("Current Graph: ", ((H.Edges.Len() * l.K) / avgEdgeSize), "  / ", l.Size)
	}

	return output

}

// SetWidth sets the current width parameter of the algorithm
func (l *LogKHybrid) SetWidth(K int) {
	l.K = K
}

// Name returns the name of the algorithm
func (l *LogKHybrid) Name() string {
	return "LogKHybrid"
}

// FindDecomp finds a decomp
func (l *LogKHybrid) FindDecomp() lib.Decomp {
	solver := LogKDecomp{
		Graph: l.Graph, K: l.K, BalFactor: l.BalFactor,
		Generator: l.Generator, hybrid: l.Predicate,
	}
	return solver.FindDecomp()
}

// FindDecompGraph finds a decomp, for an explicit graph
func (l *LogKHybrid) FindDecompGraph(Graph lib.Graph) lib.Decomp {
	l.Graph = Graph
	return l.FindDecomp()
}
