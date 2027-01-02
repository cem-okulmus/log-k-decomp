package main

import (
	"io/ioutil"
	"math"
	"testing"

	"github.com/cem-okulmus/BalancedGo/v2/lib"
)

func TestInstances(t *testing.T) {
	instances, err := readInstances("instances.csv")
	if err != nil {
		t.Fatal(err)
	}
	used, seen := make(map[string]bool), make(map[string]bool)
	for _, i := range instances {
		if seen[i.String()] {
			t.Errorf("%v is listed twice", i)
		}
		seen[i.String()], used[i.graph] = true, true
		data, err := ioutil.ReadFile("graphs/" + i.graph)
		if err != nil {
			t.Error(err)
			continue
		}
		if g, _ := lib.GetGraph(string(data)); g.Edges.Len() == 0 {
			t.Errorf("%s has no edges", i.graph)
		}
	}
	files, err := ioutil.ReadDir("graphs")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !used[f.Name()] {
			t.Errorf("graphs/%s is not used by any instance", f.Name())
		}
	}
}

func TestParseOutput(t *testing.T) {
	for _, c := range []struct {
		width, correct string
		want           answer
	}{{"3", "true", yes}, {"0", "false", no}, {"3", "false", invalid}} {
		out := "Time: 13.5 ms\nTime Composition: \nHingetree : 1.00000 ms\nDecomposition : 12.50000 ms\n\nWidth:  " + c.width + "\nCorrect:  " + c.correct + "\n"
		if got, ms, err := parseOutput(out); got != c.want || ms != 12.5 || err != nil {
			t.Errorf("got %v, %v, %v, want %v", got, ms, err, c.want)
		}
	}
	if _, _, err := parseOutput("panic"); err == nil {
		t.Error("accepted broken output")
	}
}

func TestCompare(t *testing.T) {
	s := func(ms ...float64) sample { return sample{ms: ms} }
	capped := sample{ms: []float64{1000}, capped: true}
	for _, c := range []struct {
		base, new sample
		verdict   string
		ok        bool
	}{
		{s(100, 110, 105), s(50, 55, 52), "faster", true},
		{s(50, 55, 52), s(100, 110, 105), "slower", true},
		{s(100, 200, 150), s(140, 90, 120), "~", true},
		{s(1, 2, 1), s(5, 6, 7), "too short to compare", false},
		{capped, s(100), "FASTER (at least)", true},
		{s(100), capped, "SLOWER (at least)", true},
		{capped, capped, "both timed out", false},
	} {
		if _, verdict, ok := compare(c.base, c.new); verdict != c.verdict || ok != c.ok {
			t.Errorf("%v vs %v: got %q, %v", c.base, c.new, verdict, ok)
		}
	}
	if g := geomean([]float64{0.5, 2}); math.Abs(g-1) > 1e-9 {
		t.Errorf("geomean = %v", g)
	}
}
