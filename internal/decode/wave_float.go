package decode

import (
	"encoding/binary"
	"io"
	"math"
)

type waveFloat struct {
	width   int
	native  bool
	buf     [8192]byte
	pending []byte
}

func (f *waveFloat) read(src *io.LimitedReader, p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(f.pending) == 0 {
		if src.N == 0 {
			return 0, io.EOF
		}
		n := len(f.buf) / f.width
		if len(p) < 4*n {
			n = (len(p) + 3) / 4
		}
		if left := src.N / int64(f.width); left < int64(n) {
			n = int(left)
		}
		b := f.buf[:n*f.width]
		if err := readHeader(src, b); err != nil {
			return 0, err
		}
		le := binary.LittleEndian
		for i := 0; i < n; i++ {
			var v float64
			if f.width == 8 {
				v = math.Float64frombits(le.Uint64(b[8*i:]))
			} else {
				v = float64(math.Float32frombits(le.Uint32(b[4*i:])))
			}
			var x uint32
			switch {
			case f.native:
				x = math.Float32bits(float32(v))
			case math.IsNaN(v):
				x = 0
			case v >= 2147483647.0/2147483648:
				x = 0x7fffffff
			case v <= -1:
				x = 0x80000000
			default:
				x = uint32(int64(math.RoundToEven(v * 2147483648)))
			}
			le.PutUint32(b[4*i:], x)
		}
		f.pending = b[:4*n]
	}
	n := copy(p, f.pending)
	f.pending = f.pending[n:]
	return n, nil
}
