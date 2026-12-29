// Command benchmark times log-k-decomp on a fixed set of hypergraphs, and can
// compare the working tree against another git revision. See README.md.
package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// instance is one row of instances.csv: a graph, the width to test it at, and
// whether a hypertree decomposition of that width exists.
type instance struct {
	suite, class, graph string
	width               int
	hd                  bool
}

func (i instance) String() string { return fmt.Sprintf("%s k=%d", i.graph, i.width) }

func readInstances(path string) ([]instance, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	var out []instance
	for n, row := range rows[1:] { // skip the header
		width, err := strconv.Atoi(row[3])
		if err != nil || (row[4] != "yes" && row[4] != "no") || (row[0] != "quick" && row[0] != "full") {
			return nil, fmt.Errorf("%s: bad entry %d: %v", path, n+1, row)
		}
		out = append(out, instance{row[0], row[1], row[2], width, row[4] == "yes"})
	}
	return out, nil
}

// answer is what the solver said about an instance.
type answer string

const (
	yes     answer = "yes"
	no      answer = "no"
	invalid answer = "invalid" // produced a decomposition that is not correct
	timeout answer = "timeout"
)

var (
	timeRE    = regexp.MustCompile(`(?m)^Decomposition : ([0-9.]+) ms`)
	widthRE   = regexp.MustCompile(`(?m)^Width:\s+(\d+)`)
	correctRE = regexp.MustCompile(`(?m)^Correct:\s+(true|false)`)
)

// parseOutput extracts the answer and the search time in ms. The time leaves
// out process start, parsing and the final correctness check.
func parseOutput(out string) (answer, float64, error) {
	t, w, c := timeRE.FindStringSubmatch(out), widthRE.FindStringSubmatch(out), correctRE.FindStringSubmatch(out)
	if t == nil || w == nil || c == nil {
		return "", 0, errors.New("could not parse the solver's output")
	}
	ms, err := strconv.ParseFloat(t[1], 64)
	if err != nil {
		return "", 0, err
	}
	switch {
	case c[1] == "true":
		return yes, ms, nil
	case w[1] == "0":
		return no, ms, nil
	}
	return invalid, ms, nil
}

func solve(parent context.Context, bin, graph string, width, cpu int, limit time.Duration, extra []string) (answer, float64, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()

	args := append([]string{"-bench", "-cpu", strconv.Itoa(cpu), "-graph", graph, "-width", strconv.Itoa(width)}, extra...)
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return timeout, float64(limit) / float64(time.Millisecond), nil
	}
	if ctx.Err() != nil {
		return "", 0, errors.New("interrupted")
	}
	if err != nil {
		if len(out) > 2000 {
			out = out[len(out)-2000:]
		}
		return "", 0, fmt.Errorf("%v\n%s", err, out)
	}
	return parseOutput(string(out))
}

// sample collects the runs of one version on one instance.
type sample struct {
	ms     []float64
	capped bool // hit the time limit
	wrong  answer
}

func (s sample) median() float64 {
	v := append([]float64(nil), s.ms...)
	sort.Float64s(v)
	if n := len(v); n%2 == 0 {
		return (v[n/2-1] + v[n/2]) / 2
	}
	return v[len(v)/2]
}

func (s sample) bounds() (lo, hi float64) {
	lo, hi = s.ms[0], s.ms[0]
	for _, x := range s.ms {
		lo, hi = math.Min(lo, x), math.Max(hi, x)
	}
	return lo, hi
}

func (s sample) String() string {
	if s.capped {
		return "timeout"
	}
	return fmt.Sprintf("%.1f", s.median())
}

// minTime is the time in ms below which a ratio is mostly noise.
const minTime = 10

// compare returns time(new)/time(base) and a verdict. ok is false if the ratio
// should not count towards the averages.
func compare(base, new sample) (ratio float64, verdict string, ok bool) {
	ratio = new.median() / base.median()
	switch {
	case base.capped && new.capped:
		return ratio, "both timed out", false
	case base.capped:
		return ratio, "FASTER (at least)", true
	case new.capped:
		return ratio, "SLOWER (at least)", true
	case base.median() < minTime && new.median() < minTime:
		return ratio, "too short to compare", false
	}
	baseLo, baseHi := base.bounds()
	newLo, newHi := new.bounds()
	switch {
	case newHi < baseLo && ratio < 0.95:
		return ratio, "faster", true
	case newLo > baseHi && ratio > 1.05:
		return ratio, "slower", true
	}
	return ratio, "~", true
}

func geomean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += math.Log(x)
	}
	return math.Exp(sum / float64(len(v)))
}

func command(dir, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

// extract unpacks a git revision into dir, leaving the checkout alone.
func extract(root, rev, dir string) error {
	data, err := command(root, "git", "archive", "--format=tar", rev)
	if err != nil {
		return err
	}
	for r := tar.NewReader(bytes.NewReader(data)); ; {
		h, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(h.Name))
		content, err := ioutil.ReadAll(r)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := ioutil.WriteFile(path, content, 0o644); err != nil {
			return err
		}
	}
}

type version struct{ label, bin string }

// build compiles a git revision, or the working tree if rev is empty.
func build(root, tmp, name, rev string) (version, error) {
	v := version{label: "working tree", bin: filepath.Join(tmp, name)}
	src := root
	if rev != "" {
		hash, err := command(root, "git", "rev-parse", "--short", rev+"^{commit}")
		if err != nil {
			return v, err
		}
		v.label = fmt.Sprintf("%s (%s)", rev, strings.TrimSpace(string(hash)))
		src = filepath.Join(tmp, name+"-src")
		if err := extract(root, rev, src); err != nil {
			return v, err
		}
	}
	_, err := command(src, "go", "build", "-o", v.bin, ".")
	return v, err
}

func run() error {
	base := flag.String("base", "", "git revision to compare against (default: only time one version)")
	rev := flag.String("new", "", "git revision to benchmark (default: the working tree)")
	suite := flag.String("suite", "quick", "quick, or full to add the slow instances")
	runs := flag.Int("runs", 5, "runs per instance and version")
	cpu := flag.Int("cpu", 4, "number of CPUs the solver may use")
	limit := flag.Duration("timeout", 2*time.Minute, "time limit per run")
	filter := flag.String("filter", "", "only use instances whose \"class/graph k=width\" matches this regular expression")
	extra := flag.String("args", "", "extra solver flags, e.g. \"-logk\"")
	csvPath := flag.String("csv", "", "write the time of every run to this file")
	flag.Parse()

	if flag.NArg() > 0 || *runs < 1 || *cpu < 1 || (*suite != "quick" && *suite != "full") {
		flag.Usage()
		return errors.New("invalid arguments")
	}
	match, err := regexp.Compile(*filter)
	if err != nil {
		return err
	}
	top, err := command("", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	root := strings.TrimSpace(string(top))
	dir := filepath.Join(root, "benchmark")
	all, err := readInstances(filepath.Join(dir, "instances.csv"))
	if err != nil {
		return err
	}
	var instances []instance
	for _, i := range all {
		if (*suite == "full" || i.suite == "quick") && match.MatchString(i.class+"/"+i.String()) {
			instances = append(instances, i)
		}
	}
	if len(instances) == 0 {
		return errors.New("no instances selected")
	}

	tmp, err := ioutil.TempDir("", "logk-benchmark")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { // stop the running solver, then clean up as usual
		<-interrupt
		cancel()
	}()

	var versions []version
	if *base != "" {
		v, err := build(root, tmp, "base", *base)
		if err != nil {
			return err
		}
		versions = append(versions, v)
	}
	v, err := build(root, tmp, "new", *rev)
	if err != nil {
		return err
	}
	versions = append(versions, v)

	raw := [][]string{{"version", "class", "graph", "width", "run", "answer", "ms"}}
	fmt.Printf("%d instances, %d runs each, -cpu %d of %d, limit %v, %s\n", len(instances), *runs, *cpu, runtime.NumCPU(), *limit, runtime.Version())
	if *base != "" {
		fmt.Printf("base: %s\n", versions[0].label)
	}
	fmt.Printf("new:  %s\n\nMedian search times in ms:\n\n", v.label)
	fmt.Printf("%-11s %-42s %-4s", "class", "instance", "HD?")
	if *base != "" {
		fmt.Printf(" %10s %10s %9s\n", "base", "new", "new/base")
	} else {
		fmt.Printf(" %10s %21s\n", "new", "min - max")
	}

	ratios := make(map[string][]float64)
	var classes, wrong []string
	newWrong := false
	for _, inst := range instances {
		samples := make([]sample, len(versions))
		for r := 0; r < *runs; r++ {
			for j := range versions {
				// Swap the order every round, so that neither version
				// always runs first.
				n := (j + r) % len(versions)
				s := &samples[n]
				if s.capped {
					continue // one timeout is enough
				}
				ans, ms, err := solve(ctx, versions[n].bin, filepath.Join(dir, "graphs", inst.graph), inst.width, *cpu, *limit, strings.Fields(*extra))
				if err != nil {
					return fmt.Errorf("%v, %s: %v", inst, versions[n].label, err)
				}
				s.ms = append(s.ms, ms)
				if ans == timeout {
					s.capped, s.ms = true, []float64{ms}
				} else if (ans == yes) != inst.hd || ans == invalid {
					s.wrong = ans
				}
				raw = append(raw, []string{versions[n].label, inst.class, inst.graph, strconv.Itoa(inst.width), strconv.Itoa(r + 1), string(ans), fmt.Sprintf("%.3f", ms)})
			}
		}

		hd := "no"
		if inst.hd {
			hd = "yes"
		}
		fmt.Printf("%-11s %-42s %-4s", inst.class, inst, hd)
		mark := ""
		for n, s := range samples {
			if s.wrong != "" {
				mark = "  WRONG ANSWER"
				wrong = append(wrong, fmt.Sprintf("%v: %s answered %q, expected %q", inst, versions[n].label, s.wrong, hd))
				newWrong = newWrong || n == len(samples)-1
			}
		}
		if len(samples) == 1 {
			lo, hi := samples[0].bounds()
			fmt.Printf(" %10v %21s%s\n", samples[0], fmt.Sprintf("%.1f - %.1f", lo, hi), mark)
			continue
		}
		ratio, verdict, ok := compare(samples[0], samples[1])
		fmt.Printf(" %10v %10v %9.2f  %s%s\n", samples[0], samples[1], ratio, verdict, mark)
		if ok && mark == "" { // the time of a wrong answer means nothing
			if ratios[inst.class] == nil {
				classes = append(classes, inst.class)
			}
			ratios[inst.class] = append(ratios[inst.class], ratio)
		}
	}

	if len(classes) > 0 {
		fmt.Printf("\nGeometric mean of new/base (below 1 means new is faster):\n\n")
		var total []float64
		for _, c := range classes {
			fmt.Printf("%-11s %6.2f  (%d instances)\n", c, geomean(ratios[c]), len(ratios[c]))
			total = append(total, ratios[c]...)
		}
		fmt.Printf("%-11s %6.2f  (%d instances)\n", "all", geomean(total), len(total))
	}
	if *csvPath != "" {
		f, err := os.Create(*csvPath)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := csv.NewWriter(f).WriteAll(raw); err != nil {
			return err
		}
	}
	if len(wrong) > 0 {
		fmt.Printf("\nWRONG ANSWERS:\n%s\n", strings.Join(wrong, "\n"))
	}
	if newWrong {
		return errors.New("the benchmarked version gave wrong answers")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "benchmark:", err)
		os.Exit(1)
	}
}
