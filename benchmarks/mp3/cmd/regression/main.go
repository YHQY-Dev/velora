// Command regression compares five alternating runs from compare.sh.
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type sample struct{ ns, bytes, allocs, pcm float64 }

func read(path string) map[string][]sample {
	f, err := os.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	runs := make(map[string][]sample)
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "BenchmarkStream/") {
			continue
		}
		var r sample
		for j := 2; j+1 < len(fields); j += 2 {
			v, e := strconv.ParseFloat(fields[j], 64)
			if e != nil {
				log.Fatal(e)
			}
			switch fields[j+1] {
			case "ns/op":
				r.ns = v
			case "B/op":
				r.bytes = v
			case "allocs/op":
				r.allocs = v
			case "PCM-bytes/op":
				r.pcm = v
			}
		}
		if !(r.ns > 0 && r.pcm > 0 && r.bytes > 0 && r.allocs > 0) {
			log.Fatalf("missing benchmark metrics: %s", s.Text())
		}
		runs[fields[0]] = append(runs[fields[0]], r)
	}
	if err := s.Err(); err != nil {
		log.Fatal(err)
	}
	return runs
}
func median(v []float64) float64 { sort.Float64s(v); return v[len(v)/2] }
func compare(name string, a, b []sample) (string, bool) {
	if len(a) != 5 || len(b) != 5 {
		return name + ": expected five pairs", false
	}
	var left, right, delta, alloc, mem, baseBytes, candidateBytes, baseAlloc, candidateAlloc []float64
	slow := 0
	for i, x := range a {
		y := b[i]
		if x.pcm != a[0].pcm || x.pcm != y.pcm {
			return name + ": PCM length changed", false
		}
		pct := 100 * (y.ns - x.ns) / x.ns
		if pct > 12 {
			slow++
		}
		delta = append(delta, pct)
		left = append(left, x.ns)
		right = append(right, y.ns)
		alloc = append(alloc, y.allocs-x.allocs)
		mem = append(mem, 100*(y.bytes-x.bytes)/x.bytes)
		baseBytes = append(baseBytes, x.bytes)
		candidateBytes = append(candidateBytes, y.bytes)
		baseAlloc = append(baseAlloc, x.allocs)
		candidateAlloc = append(candidateAlloc, y.allocs)
	}
	msg := fmt.Sprintf("%s: %.2f → %.2f ms, paired median %+.2f%% (%d/5 slower by >12%%), %.0f → %.0f B/op, %.0f → %.0f allocs/op", name, median(left)/1e6, median(right)/1e6, median(delta), slow, median(baseBytes), median(candidateBytes), median(baseAlloc), median(candidateAlloc))
	return msg, slow < 4 && median(alloc) <= 0 && median(mem) <= 10
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: regression results-dir")
	}
	a := read(filepath.Join(os.Args[1], "base.txt"))
	b := read(filepath.Join(os.Args[1], "candidate.txt"))
	fail := false
	for _, name := range []string{"BenchmarkStream/Stereo", "BenchmarkStream/Mono"} {
		msg, ok := compare(name, a[name], b[name])
		fmt.Println(msg)
		if !ok {
			fail = true
		}
	}
	if fail {
		log.Fatal("audio regression or invalid comparison")
	}
}
