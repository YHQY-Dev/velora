// Package musepack decodes framed Musepack SV8 streams.
package musepack

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"hash/crc32"
	"io"
	"math"
	"sync"
)

const MaxBands = 32

func onceValue[T any](f func() T) func() T {
	var once sync.Once
	var x T
	return func() T { once.Do(func() { x = f() }); return x }
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

var invalid = fault.Invalid("velora: malformed Musepack stream")
var unsupported = fault.Feature("velora: unsupported Musepack profile")

type Config struct {
	MaxBand int
	MS      bool
}
type Decoder struct {
	src                 io.Reader
	Rate, Channels      int
	Frames              int64
	skip, left          int64
	cfg                 Config
	st                  frameState
	y                   [2][36][32]float32
	syn                 [2]synthesis
	r                   bitReader
	perBlock, remaining int
	block               []byte
	pcm                 [4608]byte
	pending             []byte
	err                 error
}

func (d *Decoder) packet() (string, error) {
	var h [3]byte
	if _, e := io.ReadFull(d.src, h[:2]); e != nil {
		if e == io.EOF {
			e = io.ErrUnexpectedEOF
		}
		return "", e
	}
	n := 0
	for i := 3; i <= 7; i++ {
		if _, e := io.ReadFull(d.src, h[2:]); e != nil {
			return "", io.ErrUnexpectedEOF
		}
		n = n*128 + int(h[2]&127)
		if n > 16<<20 {
			return "", unsupported
		}
		if h[2] < 128 {
			n -= i
			if n < 0 {
				return "", invalid
			}
			if cap(d.block) < n {
				d.block = make([]byte, n)
			}
			d.block = d.block[:n]
			if _, e := io.ReadFull(d.src, d.block); e != nil {
				return "", io.ErrUnexpectedEOF
			}
			return string(h[:2]), nil
		}
	}
	return "", invalid
}
func Open(src io.Reader) (*Decoder, error) {
	var h [4]byte
	if _, e := io.ReadFull(src, h[:]); e != nil {
		return nil, e
	}
	if string(h[:]) != "MPCK" {
		return nil, unsupported
	}
	d := &Decoder{src: src}
	id, e := d.packet()
	if e != nil {
		return nil, e
	}
	p := d.block
	if id != "SH" || len(p) < 9 || binary.BigEndian.Uint32(p) != crc32.ChecksumIEEE(p[4:]) {
		return nil, invalid
	}
	if p[4] != 8 {
		return nil, unsupported
	}
	var r bitReader
	r.reset(p[5:], 8*(len(p)-5))
	total, ok := r.varint()
	if !ok || total > 1<<52 {
		return nil, invalid
	}
	start, ok := r.varint()
	if !ok || start >= total || r.remaining() != 16 {
		return nil, invalid
	}
	d.Rate = [8]int{44100, 48000, 37800, 32000}[r.bits(3)]
	d.cfg.MaxBand = int(r.bits(5)) + 1
	d.Channels = int(r.bits(4)) + 1
	d.cfg.MS = r.bit() != 0
	d.perBlock = 1 << (2 * r.bits(3))
	if d.Rate == 0 || d.cfg.MaxBand >= MaxBands || d.Channels > 2 {
		return nil, unsupported
	}
	d.skip = int64(start) + 481
	d.Frames = int64(total - start)
	d.left = d.Frames
	d.st.init()
	return d, nil
}
func (d *Decoder) frame() error {
	if d.remaining == 0 {
		for {
			id, e := d.packet()
			if e != nil {
				return e
			}
			if id == "SE" || id == "SH" {
				return invalid
			}
			if id == "AP" {
				break
			}
		}
		d.r.reset(d.block, len(d.block)*8)
		d.remaining = d.perBlock
	}
	if e := d.st.readSV8(&d.r, &d.cfg, d.remaining == d.perBlock); e != nil {
		return e
	}
	d.remaining--
	if d.remaining == 0 && d.r.remaining() >= 8 {
		return invalid
	}
	// Noise synthesis advances in readSV8. Only the preceding 960 V
	// entries are needed for a new frame, so retain one frame of preroll.
	if d.skip >= 2*1152 {
		d.skip -= 1152
		return nil
	}
	d.requantize()
	var out [1152]float32
	for c := 0; c < d.Channels; c++ {
		d.syn[c].frame(&d.y[c], out[:])
		for i, x := range out {
			v := math.RoundToEven(float64(x) * 32768)
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			binary.LittleEndian.PutUint16(d.pcm[2*(i*d.Channels+c):], uint16(int16(v)))
		}
	}
	if d.skip >= 1152 {
		d.skip -= 1152
		return nil
	}
	n := 1152 - d.skip
	if n > d.left {
		n = d.left
	}
	width := int64(2 * d.Channels)
	d.pending = d.pcm[d.skip*width : (d.skip+n)*width]
	d.skip = 0
	d.left -= n
	return nil
}

// Skip advances a freshly opened stream without packing discarded PCM.
func (d *Decoder) Skip(frames int64) error {
	d.skip += frames
	d.left -= frames
	for d.skip >= 1152 {
		if err := d.frame(); err != nil {
			d.err = err
			return err
		}
	}
	return nil
}
func (d *Decoder) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for len(d.pending) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.left == 0 {
			return 0, io.EOF
		}
		d.err = d.frame()
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
