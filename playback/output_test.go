package playback

import (
	"github.com/YHQY-Dev/velora"
	"io"
	"math"
	"testing"
)

type samples struct {
	rate, ch int
	p        []float32
}

func (s *samples) Info() velora.StreamInfo {
	return velora.StreamInfo{SampleRate: s.rate, Channels: s.ch}
}
func (s *samples) Read(p []float32) (int, error) {
	if len(p) > 37 {
		p = p[:37]
	}
	n := copy(p, s.p)
	s.p = s.p[n:]
	if len(s.p) == 0 {
		return n, io.EOF
	}
	return n, nil
}
func render(t *testing.T, s *samples, rate int, mix [][]float64) []float32 {
	t.Helper()
	o, e := New(s, rate, mix, 1)
	if e != nil {
		t.Fatal(e)
	}
	var out []float32
	var buf [31]float32
	for {
		n, e := o.Read(buf[:])
		out = append(out, buf[:n]...)
		if e == io.EOF {
			return out
		}
		if e != nil {
			t.Fatal(e)
		}
	}
}
func TestRateAndMix(t *testing.T) {
	p := make([]float32, 44100*2)
	for i := 0; i < len(p); i += 2 {
		p[i] = 1
		p[i+1] = -0.5
	}
	for _, rate := range []int{44100, 48000, 16000} {
		out := render(t, &samples{44100, 2, p}, rate, [][]float64{{0.5, 0.5}})
		if len(out) != rate {
			t.Fatal(len(out))
		}
		for _, x := range out {
			if x != 0.25 {
				t.Fatal(x)
			}
		}
	}
}
func TestDecimation(t *testing.T) {
	for _, freq := range []float64{1000, 18000} {
		p := make([]float32, 4800)
		for i := range p {
			p[i] = float32(math.Sin(2 * math.Pi * float64(i) * freq / 48000))
		}
		out := render(t, &samples{48000, 1, p}, 16000, nil)
		for i := 100; i < len(out)-100; i++ {
			want := 0.0
			if freq < 8000 {
				want = math.Sin(2 * math.Pi * float64(i) * freq / 16000)
			}
			if math.Abs(float64(out[i])-want) > 1e-5 {
				t.Fatal(freq, i, out[i], want)
			}
		}
	}
}
func TestCappedPhaseStereo(t *testing.T) {
	const rate, target = 48000, 44117
	p := make([]float32, 2*rate)
	for i := 0; i < rate; i++ {
		p[2*i] = float32(math.Sin(2 * math.Pi * 11000 * float64(i) / rate))
		p[2*i+1] = -p[2*i]
	}
	out := render(t, &samples{rate, 2, p}, target, nil)
	if len(out) != 2*target {
		t.Fatal(len(out))
	}
	for i := 100; i < target-100; i++ {
		want := math.Sin(2 * math.Pi * 11000 * float64(i) / target)
		if math.Abs(float64(out[2*i])-want) > 0.00002 || out[2*i] != -out[2*i+1] {
			t.Fatal(i, want, out[2*i])
		}
	}
}
func TestMeter(t *testing.T) {
	var peaks []Peak
	m, e := NewMeter(48000, []float64{1, 0}, 4801, func(p Peak) { peaks = append(peaks, p) })
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := m.Integrated(); ok {
		t.Fatal("empty")
	}
	p := make([]float32, 96000)
	for i := 0; i < 48000; i++ {
		p[2*i] = float32(0.1 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		p[2*i+1] = 0.5
	}
	m.Add(p[:13])
	m.Add(p[13:])
	m.Flush()
	if len(peaks) != 10 || peaks[9] != (Peak{-0.1, 0.5}) {
		t.Fatal(peaks)
	}
	if v, ok := m.Integrated(); !ok || math.Abs(v+23.0) > 0.05 {
		t.Fatal(v, ok)
	}
}
