package decode

import (
	"encoding/binary"
	"io"
	"math"
)

const CodecIMA Codec = "ima_wav"

var imaSteps = [...]int{7, 8, 9, 10, 11, 12, 13, 14, 16, 17, 19, 21, 23, 25, 28, 31, 34, 37, 41, 45, 50, 55, 60, 66, 73, 80, 88, 97, 107, 118, 130, 143, 157, 173, 190, 209, 230, 253, 279, 307, 337, 371, 408, 449, 494, 544, 598, 658, 724, 796, 876, 963, 1060, 1166, 1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026, 4428, 4871, 5358, 5894, 6484, 7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767}
var imaChange = [8]int{-1, -1, -1, -1, 2, 4, 6, 8}

// IMA rounds each shifted contribution separately. Multiplying by the
// combined coefficient before shifting changes low-level samples.
var imaDelta = func() (table [89][16]int32) {
	for i, step := range imaSteps {
		for code := 0; code < 8; code++ {
			delta := step >> 3
			if code&1 != 0 {
				delta += step >> 2
			}
			if code&2 != 0 {
				delta += step >> 1
			}
			if code&4 != 0 {
				delta += step
			}
			table[i][code], table[i][code+8] = int32(delta), -int32(delta)
		}
	}
	return
}()

type adpcmReader struct {
	codec               Codec
	coefficients        [][2]int16
	format              PCMFormat
	data                io.LimitedReader
	frames, left        int64
	block, span, skip   int
	encoded, pcm, ready []byte
	err                 error
}

func (d *adpcmReader) Format() PCMFormat { return d.format }
func (d *adpcmReader) Info() StreamInfo {
	s := info(d.codec, ContainerWAVE, d.format, d.frames)
	s.NominalBitrate = int64(d.block) * 8 * int64(s.SampleRate) / int64(d.span)
	return s
}
func (d *adpcmReader) open(src, original io.Reader, size, fact int64) (Decoder, error) {
	if d.format.Channels < 1 || d.format.Channels > 2 || d.format.SampleRate <= 0 || d.block <= 0 || d.span <= 0 || d.framesIn(d.block) != d.span {
		return nil, ErrInvalidWAVE
	}
	blocks, tail := size/int64(d.block), int(size%int64(d.block))
	if blocks > math.MaxInt64/int64(d.span)-1 {
		return nil, ErrInvalidWAVE
	}
	d.frames = blocks * int64(d.span)
	if tail != 0 {
		n := d.framesIn(tail)
		if n == 0 {
			return nil, ErrInvalidWAVE
		}
		d.frames += int64(n)
	}
	if fact > 0 {
		if fact > d.frames || d.frames-fact >= int64(d.span) {
			return nil, ErrInvalidWAVE
		}
		d.frames = fact
	}
	d.left = d.frames
	d.data = io.LimitedReader{R: src, N: size}
	s, base := seekOrigin(original)
	if s == nil {
		return d, nil
	}
	return &positioned{Decoder: d, seek: func(n int64) error {
		if n < 0 || n > d.frames {
			return ErrFrameRange
		}
		off := n / int64(d.span) * int64(d.block)
		if n == d.frames {
			off = size
		}
		if off > math.MaxInt64-base {
			return ErrFrameRange
		}
		if _, e := s.Seek(base+off, io.SeekStart); e != nil {
			return e
		}
		d.data = io.LimitedReader{R: s, N: size - off}
		d.skip = int(n % int64(d.span))
		d.left = d.frames - n
		d.ready = nil
		d.err = nil
		return nil
	}}, nil
}
func (d *adpcmReader) framesIn(size int) int {
	ch := d.format.Channels
	if d.codec == CodecMSADPCM {
		if size < 7*ch {
			return 0
		}
		return 2 + (size-7*ch)*2/ch
	}
	if size < 4*ch || size%(4*ch) != 0 {
		return 0
	}
	return 1 + 8*(size/(4*ch)-1)
}
func (d *adpcmReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(d.ready) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.left == 0 {
			return 0, io.EOF
		}
		d.err = d.next()
		if d.err != nil {
			return 0, d.err
		}
	}
	n := copy(p, d.ready)
	d.ready = d.ready[n:]
	return n, nil
}
func (d *adpcmReader) next() error {
	ch := d.format.Channels
	w := 2 * ch
	if d.encoded == nil {
		d.encoded = make([]byte, d.block)
		d.pcm = make([]byte, d.span*w)
	}
	b := d.encoded
	if int64(len(b)) > d.data.N {
		b = b[:d.data.N]
	}
	if _, e := io.ReadFull(&d.data, b); e != nil {
		if e == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return e
	}
	var err error
	if d.codec == CodecMSADPCM {
		err = d.decodeMS(b)
	} else {
		err = d.decodeIMA(b)
	}
	if err != nil {
		return err
	}
	n := int64(d.framesIn(len(b)) - d.skip)
	if n > d.left {
		n = d.left
	}
	d.ready = d.pcm[d.skip*w : (d.skip+int(n))*w]
	d.skip = 0
	d.left -= n
	return nil
}
func (d *adpcmReader) decodeIMA(b []byte) error {
	ch := d.format.Channels
	w := 2 * ch
	le := binary.LittleEndian
	// Each channel starts with its own predictor. Groups alternate by channel,
	// four bytes (eight low-nibble-first deltas) at a time.
	for c := 0; c < ch; c++ {
		h := b[4*c:]
		x, index := int(int16(le.Uint16(h))), int(h[2])
		if index > 88 || h[3] != 0 {
			return ErrInvalidWAVE
		}
		at := 2 * c
		le.PutUint16(d.pcm[at:], uint16(x))
		at += w
		for j := 4*ch + 4*c; j < len(b); j += 4 * ch {
			word := le.Uint32(b[j:])
			for k := 0; k < 8; k++ {
				code := int(word & 15)
				word >>= 4
				x += int(imaDelta[index][code])
				if x > 32767 {
					x = 32767
				} else if x < -32768 {
					x = -32768
				}
				index += imaChange[code&7]
				if index < 0 {
					index = 0
				} else if index > 88 {
					index = 88
				}
				le.PutUint16(d.pcm[at:], uint16(x))
				at += w
			}
		}
	}
	return nil
}
