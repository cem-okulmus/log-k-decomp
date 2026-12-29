# Benchmark

Shows how a change affects the performance of log-k-decomp, without running all
of HyperBench. It also checks every answer, so a change that is faster because
it is wrong gets caught.

Run everything from the repository:

```
go run ./benchmark -base main            # compare the working tree with main
go run ./benchmark -base v1.1.0 -new main    # compare two revisions
go run ./benchmark                       # only time the working tree
```

The working tree includes uncommitted changes. Other revisions are unpacked and
built in a temporary directory, so your checkout is not touched.

On a 14-core machine, comparing two versions takes about 2.5 minutes with the
default suite, and about 11 minutes with `-suite full`. One pass of the full
suite (`-suite full -runs 1`) takes about a minute, half of it for `nasa.hg`.

Useful options:

| Option | Meaning |
|---|---|
| `-suite full` | add the slow instances to the default `quick` suite |
| `-filter 'grid/'` | only run some instances; matches `class/graph k=width` |
| `-runs 3` | runs per instance and version (default 5) |
| `-cpu 1` | CPUs the solver may use (default 4) |
| `-args "-logk"` | pass extra flags to the solver |
| `-timeout 30s` | time limit per run (default 2 minutes) |
| `-csv out.csv` | save the time of every run |

## Reading the results

- Times are the solver's own search time: the median over all runs, without
  process start, parsing or the final correctness check.
- `faster` and `slower` mean that the medians differ by more than 5% and the
  slowest run of one version still beat the fastest run of the other. `~` means
  there is no clear difference.
- The averages leave out wrong answers, and instances where both versions time
  out or take less than 10 ms. If one version times out, the ratio uses the time
  limit, so the real difference is larger.
- The exit code is 1 if the benchmarked version gives a wrong answer.

The search is parallel, so times vary between runs, most of all where a
decomposition exists (`HD?` is `yes`) and the search stops at the first one
found. Close other programs, and rerun surprising results with `-filter` and
more `-runs`.

## Instances

`instances.csv` lists each graph with a width, and whether a hypertree
decomposition of that width exists (`hd`). Many graphs appear once just below
their width, where the whole search space must be refuted, and once at or above
it, where the solver has to find a decomposition.

| Class | Contents |
|---|---|
| `query` | SQL queries (TPC-DS, JOB, SQLShare) and random conjunctive queries |
| `structured` | puzzles and structured CSP and SAT problems |
| `random` | random CSP and SAT problems |
| `system` | circuits and technical systems, including NASA |
| `grid` | grids in 2, 3 and 4 dimensions |
| `clique` | K7, where the fallback added in PR #1 is very expensive |

Most real queries are solved in a few milliseconds. The ones here mainly check
the answer and the overhead; the harder queries are random.

The graphs come from [HyperBench](http://hyperbench.dbai.tuwien.ac.at), except
`nasa.hg` and `k7.hg`. The exact width of `nasa.hg` is unknown, so it is only
used to refute widths 1 and 2.

To add an instance, put the graph in `graphs/` and add a line to
`instances.csv`. Aim for 50 ms to 1 s in `quick`, and confirm the expected answer
with a second solver, such as `-det` in
[BalancedGo](https://github.com/cem-okulmus/BalancedGo). `go test ./benchmark`
checks that the list and the graphs match.
