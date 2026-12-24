// Package playback adapts decoded samples for a playback device. It does not
// open devices, choose a channel order, or modify files.
package playback

import (
	"errors"
	"github.com/YHQY-Dev/velora"
	"io"
	"math"
)

var ErrFormat = errors.New("playback: invalid rate, gain or channel matrix")

// Output reads interleaved float samples. Discard it and construct a new
// Output after repositioning the decoder; filtering uses input lookahead.
type Output struct {
	src                   velora.FloatDecoder
	in, out, rate, target int
	mix                   []float64
	diagonal              bool
	gain                  float64
	input                 []float32
	ring                  []float64
	taps, blend           []float64
	radius, phases        int
	filled, center, phase int64
	pending               []float32
	frame                 []float32
	terminal              error
}

// New adapts a decoder at its current position. Matrix rows correspond to
// output channels, columns to input channels. Nil preserves channel order.
// Use gain=1 for unity, or a linear metadata.ReplayGain.Scale result.
// The supported rate ratio is 1/8 to 8. Output is not clipped.
func New(src velora.FloatDecoder, rate int, matrix [][]float64, gain float64) (*Output, error) {
	if src == nil {
		return nil, ErrFormat
	}
	info := src.Info()
	n, r := info.Channels, info.SampleRate
	if n < 1 || n > 32 || r < 1 || r > 768000 || rate < 1 || rate > 768000 || rate > 8*r || r > 8*rate || len(matrix) > 32 || math.IsNaN(gain) || math.IsInf(gain, 0) || gain < 0 {
		return nil, ErrFormat
	}
	d := &Output{src: src, in: n, out: len(matrix), rate: r, target: rate}
	if matrix == nil {
		d.out = n
	} else if len(matrix) == 0 {
		return nil, ErrFormat
	}
	if matrix == nil {
		d.diagonal, d.gain = true, gain
	} else {
		d.mix = make([]float64, n*d.out)
		for i, row := range matrix {
			if len(row) != n {
				return nil, ErrFormat
			}
			for j, v := range row {
				v *= gain
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return nil, ErrFormat
				}
				d.mix[i*n+j] = v
			}
		}
	}
	if r != rate {
		d.filter()
	} else {
		d.phases = 1
		d.taps = []float64{1}
	}
	d.input = make([]float32, 256*n)
	d.frame = make([]float32, d.out)
	d.ring = make([]float64, (2*d.radius+257)*d.out)
	return d, nil
}

func (d *Output) Channels() int   { return d.out }
func (d *Output) SampleRate() int { return d.target }

// A symmetric Blackman-windowed sinc, widened for decimation. Exact rational
// stepping avoids duration drift; common ratios have one row per phase.
func (d *Output) filter() {
	a, b := d.rate, d.target
	for b != 0 {
		a, b = b, a%b
	}
	d.phases = d.target / a
	if d.phases > 1024 {
		d.phases = 1024
	}
	scale := math.Min(1, float64(d.target)/float64(d.rate))
	d.radius = int(math.Ceil(64 / scale))
	cut := 0.95 * scale
	width := 2*d.radius + 1
	if d.target/a > d.phases {
		d.blend = make([]float64, width)
	}
	d.taps = make([]float64, width*(d.phases+1))
	for i := 0; i <= d.phases; i++ {
		row := d.taps[i*width : (i+1)*width]
		sum := 0.0
		for j := range row {
			x := float64(j-d.radius) - float64(i)/float64(d.phases)
			if math.Abs(x) >= float64(d.radius) {
				continue
			}
			v := cut
			if x != 0 {
				v = math.Sin(math.Pi*cut*x) / (math.Pi * x)
			}
			w := math.Pi * x / float64(d.radius)
			row[j] = v * (0.42 + 0.5*math.Cos(w) + 0.08*math.Cos(2*w))
			sum += row[j]
		}
		for j := range row {
			row[j] /= sum
		}
	}
}

func (d *Output) fill() {
	used, stalls := 0, 0
	for {
		n, e := d.src.Read(d.input[used:])
		used += n
		if e != nil {
			d.terminal = e
			if used%d.in != 0 && e == io.EOF {
				d.terminal = io.ErrUnexpectedEOF
			}
			break
		}
		if used > 0 && used%d.in == 0 {
			break
		}
		if n == 0 {
			stalls++
			if stalls >= 100 {
				d.terminal = io.ErrNoProgress
				break
			}
		}
	}
	for off := 0; off+d.in <= used; off += d.in {
		dst := int(d.filled%int64(len(d.ring)/d.out)) * d.out
		if d.diagonal {
			for i, v := range d.input[off : off+d.in] {
				d.ring[dst+i] = float64(v) * d.gain
			}
			d.filled++
			continue
		}
		for ch := 0; ch < d.out; ch++ {
			v := 0.0
			for i, w := range d.mix[ch*d.in : (ch+1)*d.in] {
				v += w * float64(d.input[off+i])
			}
			d.ring[dst+ch] = v
		}
		d.filled++
	}
}
func (d *Output) next() error {
	for d.terminal == nil && d.filled <= d.center+int64(d.radius) {
		d.fill()
	}
	if d.center >= d.filled {
		return d.terminal
	}
	width := 2*d.radius + 1
	phase := d.phase * int64(d.phases)
	index := int(phase / int64(d.target))
	row := d.taps[index*width : (index+1)*width]
	// Interpolate capped phase tables instead of quantizing uncommon ratios.
	if rem := phase % int64(d.target); rem != 0 {
		frac := float64(rem) / float64(d.target)
		next := d.taps[(index+1)*width : (index+2)*width]
		for i, v := range row {
			d.blend[i] = v + frac*(next[i]-v)
		}
		row = d.blend
	}
	first := d.center - int64(d.radius)
	size := int64(len(d.ring) / d.out)
	if d.out == 2 && first >= 0 && first+int64(width) <= d.filled {
		pos := int(first%size) * 2
		var l, r float64
		for _, w := range row {
			l += w * d.ring[pos]
			r += w * d.ring[pos+1]
			pos += 2
			if pos == len(d.ring) {
				pos = 0
			}
		}
		d.frame[0], d.frame[1] = float32(l), float32(r)
	} else {
		for ch := range d.frame {
			v := 0.0
			if first >= 0 && first+int64(width) <= d.filled {
				// Interior windows wrap at most once. Avoid a division per tap.
				pos := int(first%size)*d.out + ch
				for _, w := range row {
					v += d.ring[pos] * w
					pos += d.out
					if pos >= len(d.ring) {
						pos = ch
					}
				}
			} else {
				for i, w := range row {
					pos := first + int64(i)
					if pos < 0 {
						pos = 0
					} else if pos >= d.filled {
						pos = d.filled - 1
					}
					v += d.ring[int(pos%size)*d.out+ch] * w
				}
			}
			d.frame[ch] = float32(v)
		}
	}
	d.phase += int64(d.rate)
	d.center += d.phase / int64(d.target)
	d.phase %= int64(d.target)
	d.pending = d.frame
	return nil
}
func (d *Output) Read(p []float32) (int, error) {
	n := 0
	for n < len(p) {
		if len(d.pending) == 0 {
			if e := d.next(); e != nil {
				return n, e
			}
		}
		m := copy(p[n:], d.pending)
		n += m
		d.pending = d.pending[m:]
	}
	return n, nil
}
