// Package flac implements native FLAC decoding as specified by RFC 9639.
package flac

import (
	"bufio"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
)

var (
	ErrInvalid     = fault.Invalid("velora: invalid FLAC stream")
	ErrUnsupported = fault.Feature("velora: unsupported FLAC format")
)

type Reader struct {
	Rate, Channels, Depth  int
	src                    bufio.Reader
	minBlock, maxBlock     int
	total, decoded, frames uint64
	variable, short        bool
	samples                []int64
	pcm                    []byte
	bufferedBytes          int
	pending                []byte
	terminal               error
	Digest                 [16]byte
	index                  *seekIndex
	raw                    bool
}

func truncated(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// Open parses STREAMINFO and skips other metadata without allocating space
// for pictures or comments. PCM buffers are allocated only after a valid header.
func Open(src io.Reader) (*Reader, error) {
	// The two destinations passed through io.Reader escape together.
	meta := &struct {
		header [42]byte
		skip   io.LimitedReader
	}{}
	h := meta.header[:]
	if _, err := io.ReadFull(src, h[:]); err != nil {
		return nil, truncated(err)
	}
	if string(h[:4]) != "fLaC" || binary.BigEndian.Uint32(h[4:])&0x7fffffff != 34 {
		return nil, ErrInvalid
	}
	info := binary.BigEndian.Uint64(h[18:26])
	r := &Reader{
		Rate:     int(info >> 44),
		Channels: int(info>>41&7) + 1,
		Depth:    int(info>>36&31) + 1,
		total:    info & ((1 << 36) - 1),
		minBlock: int(binary.BigEndian.Uint16(h[8:])),
		maxBlock: int(binary.BigEndian.Uint16(h[10:])),
	}
	copy(r.Digest[:], h[26:42])
	if r.minBlock < 16 || r.maxBlock < r.minBlock || r.Depth < 4 {
		return nil, ErrInvalid
	}
	if r.Rate == 0 {
		return nil, ErrUnsupported
	}
	skip := &meta.skip
	skip.R = src
	for last := h[4]&128 != 0; !last; {
		if _, err := io.ReadFull(src, h[:4]); err != nil {
			return nil, truncated(err)
		}
		kind := h[0] & 127
		if kind == 0 || kind == 127 {
			return nil, ErrInvalid
		}
		last = h[0]&128 != 0
		size := binary.BigEndian.Uint32(h[:4]) & 0xffffff
		skip.N = int64(size)
		if _, err := io.Copy(io.Discard, skip); err != nil {
			return nil, truncated(err)
		}
		if skip.N != 0 {
			return nil, io.ErrUnexpectedEOF
		}
	}
	r.src.Reset(src)
	return r, nil
}

func (r *Reader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.terminal != nil {
		return 0, r.terminal
	}
	if len(r.pending) == 0 {
		if err := r.decodeInto(p); err != nil {
			r.terminal = err
			return 0, err
		}
		if len(r.pending) <= len(p) {
			n := len(r.pending)
			r.pending = nil
			return n, nil
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

func (r *Reader) next() error { return r.decodeInto(nil) }

// Only use caller storage for whole, CRC-checked frames. Read clears the
// temporary pending reference before returning to the caller.
func (r *Reader) decodeInto(dst []byte) error {
	if _, err := r.src.Peek(1); err != nil {
		if err == io.EOF && (r.frames == 0 || r.total != 0 && r.decoded != r.total) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if r.short {
		return ErrInvalid
	}
	b := bitReader{src: &r.src}
	n, layout, err := r.header(&b)
	if err != nil {
		return err
	}
	if n > r.maxBlock || (r.total != 0 && r.decoded+uint64(n) > r.total) {
		return ErrInvalid
	}
	// STREAMINFO may advertise a much larger upper bound than any
	// actual frame. Grow only when a validated frame needs the space.
	if size := n * r.Channels; len(r.samples) < size {
		r.samples = make([]int64, size)
	}
	for c := 0; c < r.Channels; c++ {
		width := r.Depth
		if ((layout == 8 || layout == 10) && c == 1) || (layout == 9 && c == 0) {
			width++
		}
		if err := b.subframe(r.samples[c*n:(c+1)*n], width); err != nil {
			return err
		}
	}
	if b.take(b.left) != 0 {
		return ErrInvalid
	}
	b.take(16)
	if b.err != nil {
		return b.err
	}
	if b.crc != 0 {
		return ErrInvalid
	}
	size := n * r.Channels * r.Bytes()
	if len(dst) < size {
		if len(r.pcm) < size {
			r.pcm = make([]byte, len(r.samples)*r.Bytes())
		}
		dst = r.pcm
		r.bufferedBytes = size
	} else {
		// The caller owns dst and may overwrite it immediately.
		r.bufferedBytes = 0
	}
	if err := r.pack(dst[:size], n, layout); err != nil {
		return err
	}
	if r.index != nil {
		r.index.record(r.frames, r.decoded, b.consumed)
	}
	r.decoded += uint64(n)
	r.frames++
	r.short = n < r.minBlock || (!r.variable && n < r.maxBlock)
	r.pending = dst[:size]
	return nil
}

// Bytes is the byte-aligned output sample width. The FLAC digest uses
// sign-extended samples, whereas public PCM is left-aligned.
func (r *Reader) Bytes() int  { return (r.Depth + 7) / 8 }
func (r *Reader) DigestMode() { r.raw = true }

func (r *Reader) interleave(n, layout int) error { return r.pack(r.pcm, n, layout) }
func (r *Reader) pack(output []byte, n, layout int) error {
	// Mono S16 needs neither channel interleaving nor bit-depth padding.
	if r.Channels == 1 && r.Depth == 16 {
		dst := output[:2*n]
		for i, v := range r.samples[:n] {
			if int64(int16(v)) != v {
				return ErrInvalid
			}
			binary.LittleEndian.PutUint16(dst[2*i:], uint16(v))
		}
		return nil
	}
	start := 0
	if r.Channels == 2 && r.Depth%8 == 0 && !(r.raw && r.Depth == 8) {
		var err error
		start, err = packStereo(output, r.samples[:n], r.samples[n:2*n], r.Depth, layout)
		if err != nil {
			return err
		}
	}
	// RFC 9639 §4.2: restore the omitted low bit of mid from side parity.
	for i := start; layout >= 8 && i < n; i++ {
		a, b := r.samples[i], r.samples[n+i]
		switch layout {
		case 8:
			r.samples[n+i] = a - b
		case 9:
			r.samples[i] = a + b
		case 10:
			right := a - (b >> 1)
			r.samples[i], r.samples[n+i] = right+b, right
		}
	}
	pos := start * r.Channels * r.Bytes()
	for i := start; i < n; i++ {
		for c := 0; c < r.Channels; c++ {
			v := r.samples[c*n+i]
			if !fits(v, r.Depth) {
				return ErrInvalid
			}
			if !r.raw {
				v <<= r.Bytes()*8 - r.Depth
				if r.Bytes() == 1 {
					v += 128
				}
			}
			for shift := 0; shift < r.Depth; shift += 8 {
				output[pos] = byte(v >> shift)
				pos++
			}
		}
	}
	return nil
}
