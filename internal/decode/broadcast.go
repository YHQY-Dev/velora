package decode

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	audio "github.com/YHQY-Dev/velora/v2/internal/broadcast"
	"github.com/YHQY-Dev/velora/v2/internal/broadcast/asf"
	"github.com/YHQY-Dev/velora/v2/internal/broadcast/dolby"
	"github.com/YHQY-Dev/velora/v2/internal/broadcast/wma"
)

const (
	CodecAC3          Codec     = "ac3"
	CodecEAC3         Codec     = "eac3"
	CodecWMA          Codec     = "wma"
	ContainerAC3      Container = "ac3"
	ContainerEAC3     Container = "eac3"
	ContainerASF      Container = "asf"
	ContainerMatroska Container = "matroska"
)

// broadcastStream consumes one bounded access unit at a time. WMA may emit
// several frames per superframe; all plane references expire on the next call.
type broadcastStream struct {
	s            StreamInfo
	native       bool
	buf          []byte
	off          int
	pos          int64
	err          error
	next         func(func([][]float32) error) error
	restart      func(broadcastPoint) error
	index        broadcastIndex
	output       func([][]float32) error
	discardUntil int64
}

func newBroadcast(f audio.Format, c Codec, k Container) *broadcastStream {
	s := info(c, k, PCMFormat{SampleRate: f.RateHz, Channels: len(f.Layout), BitsPerSample: 16}, -1)
	s.Layout = 0
	for _, p := range f.Layout {
		s.Layout |= ChannelLayout(p)
	}
	return &broadcastStream{s: s}
}
func (b *broadcastStream) Info() StreamInfo { return b.s }
func (b *broadcastStream) Format() PCMFormat {
	bits := 16
	if b.native {
		bits = 32
	}
	return PCMFormat{SampleRate: b.s.SampleRate, Channels: b.s.Channels, BitsPerSample: bits}
}
func (b *broadcastStream) emit(p [][]float32) error {
	w := b.Format().BitsPerSample / 8
	size := len(p[0]) * len(p) * w
	n := len(b.buf)
	// A superframe can emit several blocks. Advance past whole blocks
	// before the target, but keep the target block and every later one.
	// Skipped bytes must never appear in the buffered backward-seek range.
	if n == 0 && b.discardUntil-b.pos >= int64(size) {
		b.pos += int64(size)
		return nil
	}
	if cap(b.buf) < n+size {
		capacity := n + size
		if capacity < 2*cap(b.buf) {
			capacity = 2 * cap(b.buf)
		}
		q := make([]byte, n+size, capacity)
		copy(q, b.buf)
		b.buf = q
	} else {
		b.buf = b.buf[:n+size]
	}
	dst := b.buf[n:]
	for i := range p[0] {
		for _, ch := range p {
			x := ch[i]
			if b.native {
				binary.LittleEndian.PutUint32(dst, math.Float32bits(x))
			} else {
				v := math.Round(float64(x) * 32768)
				if v > 32767 {
					v = 32767
				} else if v < -32768 {
					v = -32768
				}
				binary.LittleEndian.PutUint16(dst, uint16(int16(v)))
			}
			dst = dst[w:]
		}
	}
	return nil
}
func (b *broadcastStream) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}
	for b.off == len(b.buf) {
		if b.err != nil {
			return 0, b.err
		}
		b.off = 0
		b.buf = b.buf[:0]
		b.err = b.next(b.output)
	}
	n := copy(dst, b.buf[b.off:])
	b.off += n
	b.pos += int64(n)
	return n, nil
}
func packetError(err error) error {
	if err == nil || errors.Is(err, ErrUnsupported) || errors.Is(err, ErrCorrupt) || errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrCorrupt, err)
}
func InspectBroadcast(src io.ReaderAt, size int64, asfFile bool) (StreamInfo, error) {
	if asfFile {
		h, e := asf.Inspect(src, size)
		if e != nil {
			return StreamInfo{}, e
		}
		if !h.Supported() {
			return StreamInfo{}, ErrUnsupported
		}
		f, e := wma.Inspect(h.CodecConfig)
		if e != nil {
			return StreamInfo{}, packetError(e)
		}
		s := newBroadcast(f, CodecWMA, ContainerASF).s
		s.NominalBitrate = int64(binary.LittleEndian.Uint32(h.CodecConfig[8:])) * 8
		return s, nil
	}
	var buf [dolby.MaxSyncframeSize]byte
	p, e := dolby.ReadSyncframe(io.NewSectionReader(src, 0, size), buf[:])
	if e != nil {
		return StreamInfo{}, e
	}
	h, _, e := dolby.ParseSyncframe(p, dolby.IsEnhanced(p))
	if e != nil {
		return StreamInfo{}, packetError(e)
	}
	if h.StreamType == dolby.StreamDependent {
		return StreamInfo{}, ErrUnsupported
	}
	c, k := CodecAC3, ContainerAC3
	if h.Enhanced {
		c, k = CodecEAC3, ContainerEAC3
	}
	return newBroadcast(h.Format(), c, k).s, nil
}
func openDolby(input, original io.Reader, o options) (Decoder, error) {
	s, pos := seekOrigin(original)
	src := bufio.NewReaderSize(input, 8192)
	scratch := make([]byte, dolby.MaxSyncframeSize)
	first, e := dolby.ReadSyncframe(src, scratch)
	if e != nil {
		return nil, e
	}
	enhanced := dolby.IsEnhanced(first)
	d, e := dolby.NewDecoder(first, enhanced)
	if e != nil {
		return nil, packetError(e)
	}
	c, k := CodecAC3, ContainerAC3
	if enhanced {
		c, k = CodecEAC3, ContainerEAC3
	}
	b := newBroadcast(d.PCMFormat(), c, k)
	b.output = b.emit
	var offset int64
	initial := d.NoiseState()
	b.next = func(emit func([][]float32) error) error {
		packet := first
		first = nil
		if packet == nil {
			var err error
			packet, err = dolby.ReadSyncframe(src, scratch)
			if err != nil {
				return err
			}
		}
		point := broadcastPoint{offset: offset}
		state := d.NoiseState()
		offset += int64(len(packet))
		p, err := d.Decode(packet)
		if err != nil {
			return packetError(err)
		}
		if err = emit(p); err == nil {
			b.remember(point, &state, nil)
		}
		return err
	}
	if s == nil {
		return b, nil
	}
	b.configure(o, 0)
	b.restart = func(point broadcastPoint) error {
		if _, err := s.Seek(pos-4+point.offset, io.SeekStart); err != nil {
			return err
		}
		src.Reset(s)
		first = nil
		offset = point.offset
		if point.pos == 0 {
			d.Reset(initial)
			return nil
		}
		d.Reset(*point.dither)
		packet, err := dolby.ReadSyncframe(src, scratch)
		if err != nil {
			return err
		}
		offset += int64(len(packet))
		_, err = d.Decode(packet)
		return packetError(err)
	}
	return &positioned{b, b.seek}, nil
}
func openASF(src io.ReaderAt, size int64, o options) (Decoder, error) {
	config, p, e := asf.Open(src, size)
	if e != nil {
		return nil, e
	}
	d, e := wma.Open(config)
	if e != nil {
		return nil, packetError(e)
	}
	b := newBroadcast(d.PCMFormat(), CodecWMA, ContainerASF)
	b.s.NominalBitrate = int64(binary.LittleEndian.Uint32(config[8:])) * 8
	align := p.CodecBlockBytes()
	var object []byte
	var blockIndex int
	b.output = b.emit
	b.configure(o, d.CheckpointBytes())
	b.next = func(emit func([][]float32) error) error {
		if len(object) == 0 {
			var err error
			blockIndex = 0
			object, err = p.Next(context.Background())
			if err == io.EOF {
				if e := d.Drain(emit); e != nil {
					return packetError(e)
				}
				return io.EOF
			}
			if err != nil {
				return err
			}
			if align == 0 || len(object) == 0 || len(object)%align != 0 {
				return ErrCorrupt
			}
		}
		block := object[:align]
		object = object[align:]
		noise, fixed := d.NoiseState()
		err := packetError(d.Decode(block, emit))
		if err == nil && b.index.limit != 0 {
			off, i := p.Origin()
			var history *wma.Decoder
			if !fixed {
				history = d
			}
			b.remember(broadcastPoint{offset: off, object: i, block: blockIndex, noise: noise}, nil, history)
		}
		blockIndex++
		return err
	}
	b.restart = func(point broadcastPoint) error {
		err := p.Restart(point.offset)
		if err != nil {
			return err
		}
		object = nil
		if point.pos == 0 {
			if _, fixed := d.NoiseState(); !fixed {
				d, err = wma.Open(config)
				return packetError(err)
			}
			d.ResetFixed(0, false)
			return nil
		}
		for i := 0; i <= point.object; i++ {
			object, err = p.Next(context.Background())
			if err != nil {
				return err
			}
		}
		if align <= 0 || len(object)%align != 0 || point.block >= len(object)/align {
			return ErrCorrupt
		}
		blockIndex = point.block + 1
		at := point.block * align
		block := object[at : at+align]
		object = object[at+align:]
		if point.history != nil {
			// Snapshot already includes this superframe and its trailing bits.
			d.Restore(point.history)
			return nil
		}
		d.ResetFixed(point.noise, true)
		return packetError(d.Decode(block, func([][]float32) error { return nil }))
	}
	return &positioned{b, b.seek}, nil
}
