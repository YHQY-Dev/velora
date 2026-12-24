package playback

import (
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/YHQY-Dev/velora"
)

// Check the whole path, including WAV sign conversion, K weighting, partial
// channel frames and gating, independently of the analytical power tests.
func integratedFile(t *testing.T, path string, weights []float64) float64 {
	t.Helper()
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	d, e := velora.OpenFloat32(f)
	if e != nil {
		t.Fatal(e)
	}
	if d.Info().Channels != len(weights) {
		t.Fatal("unexpected channel count", d.Info())
	}
	m, e := NewMeter(d.Info().SampleRate, weights, 0, nil)
	if e != nil {
		t.Fatal(e)
	}
	var buf [4093]float32
	for {
		n, e := d.Read(buf[:])
		m.Add(buf[:n])
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if n == 0 {
			t.Fatal(io.ErrNoProgress)
		}
	}
	v, ok := m.Integrated()
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		t.Fatal("no finite gated result", v)
	}
	return v
}

// Supply local copies of Tech 3341 Table 1 cases, numbered by test, not by
// distribution filename. Case 6 is 5.0 in L/R/C/Ls/Rs order.
func TestEBUReferenceFiles(t *testing.T) {
	dir := os.Getenv("VELORA_EBU")
	if dir == "" {
		t.Skip("set VELORA_EBU to a directory with cases 01.wav through 06.wav")
	}
	for i, want := range []float64{-23, -33, -23, -23, -23, -23} {
		name := fmt.Sprintf("%02d.wav", i+1)
		t.Run(name, func(t *testing.T) {
			w := []float64{1, 1}
			if i == 5 {
				w = []float64{1, 1, 1, 1.41, 1.41}
			}
			got := integratedFile(t, filepath.Join(dir, name), w)
			if math.Abs(got-want) > .1 {
				t.Fatalf("got %.4f, want %.1f LUFS", got, want)
			}
		})
	}
}

func TestMeterFFmpeg(t *testing.T) {
	dir, ff := os.Getenv("VELORA_SPEECH_WAV"), os.Getenv("FFMPEG")
	if dir == "" || ff == "" {
		t.Skip("set VELORA_SPEECH_WAV and FFMPEG for mono speech reference")
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	re := regexp.MustCompile(`I:\s+(-?[0-9]+\.[0-9]+) LUFS`)
	count := 0
	var worst float64
	for _, f := range files {
		if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".wav" {
			continue
		}
		info, e := f.Info()
		if e != nil {
			t.Fatal(e)
		}
		if info.Size() < 12000 {
			continue
		}
		path := filepath.Join(dir, f.Name())
		got := integratedFile(t, path, []float64{1})
		out, e := exec.Command(ff, "-nostdin", "-hide_banner", "-nostats", "-i", path, "-af", "ebur128=framelog=verbose", "-f", "null", "-").CombinedOutput()
		if e != nil {
			t.Fatal(e, string(out))
		}
		values := re.FindAllSubmatch(out, -1)
		if len(values) == 0 {
			t.Fatal(string(out))
		}
		want, e := strconv.ParseFloat(string(values[len(values)-1][1]), 64)
		if e != nil {
			t.Fatal(e)
		}
		delta := math.Abs(got - want)
		if delta > .1 {
			t.Fatalf("%s got %.4f, FFmpeg %.1f LUFS", f.Name(), got, want)
		}
		worst = math.Max(worst, delta)
		count++
		if count == 20 {
			break
		}
	}
	if count == 0 {
		t.Fatal("no eligible recordings")
	}
	t.Logf("%d comparisons; maximum absolute difference %.4f LU", count, worst)
}
