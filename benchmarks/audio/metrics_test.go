//go:build linux || windows || darwin

package audio

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/YHQY-Dev/velora/v2"
)

type metrics map[string]float64

func snapshot() runtime.MemStats { var s runtime.MemStats; runtime.ReadMemStats(&s); return s }
func (m metrics) phase(name string, a, b runtime.MemStats) {
	m[name+"_bytes"] = float64(b.TotalAlloc - a.TotalAlloc)
	m[name+"_allocs"] = float64(b.Mallocs - a.Mallocs)
}
func (m metrics) distribution(name string, v []int64) {
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	for _, p := range []int{50, 95, 99, 100} {
		m[fmt.Sprintf("%s_p%d_us", name, p)] = float64(v[(len(v)*p-1)/100]) / 1e3
	}
}
func (m metrics) playback(t *testing.T, data []byte, ms int, pace bool) {
	d := open(t, pipe{bytes.NewReader(data)})
	rate := d.Format().SampleRate
	block := make([]byte, 4*((rate*ms+999)/1000))
	times := make([]int64, 0, 31000/ms)
	name := fmt.Sprintf("read%d", ms)
	if pace {
		name = "paced" + strconv.Itoa(ms)
	}
	clock := stopwatch()
	misses, frames := 0, 0
	a := snapshot()
	cpu, _ := process()
	start := time.Now()
	for {
		begin := clock()
		n, e := io.ReadFull(d, block)
		if e == io.EOF {
			break
		}
		if e != nil && e != io.ErrUnexpectedEOF {
			t.Fatal(e)
		}
		times = append(times, clock()-begin)
		frames += n / 4
		if pace {
			deadline := start.Add(time.Second * time.Duration(frames) / time.Duration(rate))
			if delay := time.Until(deadline); delay > 0 {
				time.Sleep(delay)
			} else {
				misses++
			}
		}
	}
	end, _ := process()
	b := snapshot()
	if frames == 0 {
		t.Fatal("empty stream")
	}
	m.distribution(name, times)
	if pace {
		m[name+"_core_pct"] = float64(end-cpu) * 100 / float64(time.Since(start))
		m[name+"_misses"] = float64(misses)
		m[name+"_gc"] = float64(b.NumGC - a.NumGC)
	}
}
func (m metrics) retained(t *testing.T, data []byte, buf []byte, index bool) {
	const count = 4
	var keep [count]velora.Decoder
	runtime.GC()
	runtime.GC()
	base := snapshot()
	for i := range keep {
		var src io.Reader = bytes.NewReader(data)
		if !index {
			src = pipe{src}
		}
		keep[i] = open(t, src)
		drain(t, keep[i], buf, false)
	}
	runtime.GC()
	runtime.GC()
	end := snapshot()
	runtime.KeepAlive(keep)
	name := "pipe"
	if index {
		name = "indexed"
	}
	m[name+"_live_bytes"] = float64(int64(end.HeapAlloc)-int64(base.HeapAlloc)) / count
}
func (m metrics) parallel(t *testing.T, data []byte, total int, workers int) {
	var wg sync.WaitGroup
	wg.Add(workers)
	iterations := max(3, int(100/m["wall_ms"]))
	start := time.Now()
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			buf := make([]byte, 4608)
			for j := 0; j < iterations; j++ {
				d, e := velora.Open(pipe{bytes.NewReader(data)})
				if e != nil {
					t.Error(e)
					return
				}
				n, e := io.CopyBuffer(struct{ io.Writer }{io.Discard}, d, buf)
				if e != nil || n != int64(total) {
					t.Error(n, e)
					return
				}
			}
		}()
	}
	wg.Wait()
	m[fmt.Sprintf("workers%d_mib_s", workers)] = float64(total) * float64(workers*iterations) / (1 << 20) / time.Since(start).Seconds()
}
func (m metrics) measure(t *testing.T, data []byte) {
	buf := make([]byte, 4608)
	decode := func() int { return drain(t, open(t, pipe{bytes.NewReader(data)}), buf, false) }
	cold := snapshot()
	total := decode()
	m.phase("cold_full", cold, snapshot())
	if total < 4 {
		t.Fatal("short stream")
	}
	runtime.GC()
	decode()
	a := snapshot()
	d := open(t, pipe{bytes.NewReader(data)})
	b := snapshot()
	drain(t, d, buf, true)
	c := snapshot()
	drain(t, d, buf, false)
	z := snapshot()
	m.phase("open", a, b)
	m.phase("first_read", b, c)
	m.phase("remaining", c, z)
	m.phase("full", a, z)
	rate := d.Format().SampleRate
	cpu, _ := process()
	start := time.Now()
	n := 0
	for time.Since(start) < 350*time.Millisecond || n < 3 {
		if decode() != total {
			t.Fatal("length changed")
		}
		n++
	}
	elapsed := time.Since(start)
	end, peak := process()
	m["peak_process_bytes"] = float64(peak)
	m["input_bytes"] = float64(len(data))
	m["gomaxprocs"] = float64(runtime.GOMAXPROCS(0))
	m["wall_ms"] = float64(elapsed) / 1e6 / float64(n)
	m["cpu_ms"] = float64(end-cpu) / 1e6 / float64(n)
	m["realtime_x"] = float64(total) / 4 / float64(rate) * 1000 / m["wall_ms"]
	m["cpu_ns_frame"] = m["cpu_ms"] * 4e6 / float64(total)
	m["frames_s"] = float64(rate) * m["realtime_x"]
	after := snapshot()
	m["batch_gc"] = float64(after.NumGC - z.NumGC)
	m["batch_decodes"] = float64(n)
	m["batch_gc_pause_us"] = float64(after.PauseTotalNs-z.PauseTotalNs) / 1000
	clock := stopwatch()
	clock()
	var first [100]int64
	for i := range first {
		begin := clock()
		drain(t, open(t, pipe{bytes.NewReader(data)}), buf, true)
		first[i] = clock() - begin
	}
	m.distribution("first", first[:])
	m.retained(t, data, buf, false)
	m.retained(t, data, buf, true)
	if os.Getenv("LONG_PLAY") == "1" {
		m.longPlay(t, data, buf, total)
	}
	s := open(t, bytes.NewReader(data)).(velora.SeekableDecoder)
	drain(t, s, buf, false)
	var seeks [100]int64
	seek := func(i int) {
		if err := s.SeekFrame(int64((i*37)%100) * int64(total/4) / 100); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(s, buf[:4]); err != nil {
			t.Fatal(err)
		}
	}
	for i := range seeks {
		begin := clock()
		seek(i)
		seeks[i] = clock() - begin
	}
	// Keep timer calls (notably QueryPerformanceCounter) out of MemStats.
	a = snapshot()
	for i := range seeks {
		seek(i)
	}
	m.phase("100seeks", a, snapshot())
	m.distribution("seek", seeks[:])
	for _, workers := range []int{1, 2, 4} {
		m.parallel(t, data, total, workers)
	}
	for _, ms := range []int{5, 10, 20, 50} {
		m.playback(t, data, ms, false)
		if os.Getenv("PACE") == "all" || os.Getenv("PACE") == strconv.Itoa(ms) {
			m.playback(t, data, ms, true)
		}
	}
}

// Run each codec in its own process. Encoding and reference decoding never
// contribute to the worker's CPU or process high-water marks.
func TestMetricWorker(t *testing.T) {
	path := os.Getenv("VELORA_WORKER_REPORT")
	if path == "" {
		t.SkipNow()
	}
	size, e := strconv.Atoi(os.Getenv("VELORA_INPUT_BYTES"))
	if e != nil || size <= 0 {
		t.Fatal("invalid input length")
	}
	data := make([]byte, size)
	_, e = io.ReadFull(os.Stdin, data)
	if e != nil {
		t.Fatal(e)
	}
	m := metrics{}
	m.measure(t, data)
	for key, v := range m {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			t.Fatalf("invalid %s: %v", key, m)
		}
	}
	save(t, path, m)
}
func save(t *testing.T, path string, v any) {
	p, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, p, 0644); e != nil {
		t.Fatal(e)
	}
}
func TestMetrics(t *testing.T) {
	dir := os.Getenv("METRICS")
	if dir == "" {
		t.SkipNow()
	}
	if os.Getenv("FFMPEG") == "" {
		t.Fatal("METRICS requires FFMPEG")
	}
	switch os.Getenv("PACE") {
	case "", "5", "10", "20", "50", "all":
	default:
		t.Fatal("PACE must be 5, 10, 20, 50 or all")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	rows := map[string]metrics{}
	for _, f := range formats {
		data := input(t, f)
		path := filepath.Join(t.TempDir(), "row.json")
		cmd := exec.Command(os.Args[0], "-test.run=^TestMetricWorker$")
		cmd.Env = append(os.Environ(), "VELORA_WORKER_REPORT="+path, "VELORA_INPUT_BYTES="+strconv.Itoa(len(data)))
		cmd.Stdin = bytes.NewReader(data)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %v %s", f.name, e, out)
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		m := metrics{}
		if e = json.Unmarshal(raw, &m); e != nil {
			t.Fatal(e)
		}
		if f.name == "Opus" {
			_, peak, snr := accuracy(t, f, data, true)
			m["native_s16_peak_error"] = peak
			if !math.IsInf(snr, 0) {
				m["native_s16_snr_db"] = snr
			}
		}
		samples, peak, snr := accuracy(t, f, data, false)
		m["samples"] = float64(samples)
		m["peak_error"] = peak
		if !math.IsInf(snr, 0) {
			m["snr_db"] = snr
		}
		rows[f.name] = m
		if os.Getenv("AUDIO_SOURCE") == "" {
			checkBudget(t, f.name, m)
		}
	}
	writeReports(t, dir, rows)
}

func writeReports(t *testing.T, dir string, rows map[string]metrics) {
	save(t, filepath.Join(dir, "metrics.json"), rows)
	var csv, md bytes.Buffer
	csv.WriteString("codec,metric,value\n")
	fmt.Fprintf(&md, "%s %s/%s\n\n|Metric|", runtime.Version(), runtime.GOOS, runtime.GOARCH)
	keys := map[string]bool{}
	for _, f := range formats {
		fmt.Fprintf(&md, "%s|", f.name)
		for k := range rows[f.name] {
			keys[k] = true
		}
	}
	md.WriteString("\n|---|")
	for range formats {
		md.WriteString("---:|")
	}
	md.WriteByte('\n')
	var names []string
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		fmt.Fprintf(&md, "|%s|", k)
		for _, f := range formats {
			v, ok := rows[f.name][k]
			if ok {
				fmt.Fprintf(&csv, "%s,%s,%g\n", f.name, k, v)
				fmt.Fprintf(&md, "%.3f|", v)
			} else {
				md.WriteString("—|")
			}
		}
		md.WriteByte('\n')
	}
	for file, p := range map[string][]byte{"metrics.md": md.Bytes(), "metrics.csv": csv.Bytes()} {
		if e := os.WriteFile(filepath.Join(dir, file), p, 0644); e != nil {
			t.Fatal(e)
		}
	}
}
