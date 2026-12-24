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
	s       StreamInfo
	native  bool
	buf     []byte
	off     int
	pos     int64
	err     error
	next    func(func([][]float32) error) error
	restart func() (*broadcastStream, error)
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
	if cap(b.buf) < n+size {
		q := make([]byte, n+size)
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
		b.err = b.next(b.emit)
	}
	n := copy(dst, b.buf[b.off:])
	b.off += n
	b.pos += int64(n)
	return n, nil
}
func (b *broadcastStream) seek(frame int64) error {
	width := int64(b.s.Channels * b.Format().BitsPerSample / 8)
	if frame < 0 || frame > math.MaxInt64/width {
		return ErrFrameRange
	}
	target := frame * width
	if target < b.pos {
		fresh, e := b.restart()
		if e != nil {
			return e
		}
		fresh.native = b.native
		fresh.restart = b.restart
		*b = *fresh
	}
	_, e := io.CopyN(io.Discard, b, target-b.pos)
	if e == io.EOF {
		return ErrFrameRange
	}
	return e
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
			return StreamInfo{}, packetError(e)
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
		return StreamInfo{}, packetError(e)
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
func openDolby(src, original io.Reader) (Decoder, error) {
	s, pos := seekOrigin(original)
	b, e := startDolby(src)
	if e != nil || s == nil {
		return b, e
	}
	b.restart = func() (*broadcastStream, error) {
		if _, e := s.Seek(pos-4, io.SeekStart); e != nil {
			return nil, e
		}
		return startDolby(s)
	}
	return &positioned{b, b.seek}, nil
}
func startDolby(src io.Reader) (*broadcastStream, error) {
	// Coalesce sync prefixes and bodies into sequential reads. Restarts
	// construct a fresh buffer at the original stream offset.
	src = bufio.NewReaderSize(src, 8192)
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
		p, err := d.Decode(packet)
		if err != nil {
			return packetError(err)
		}
		return emit(p)
	}
	return b, nil
}
func openASF(src io.ReaderAt, size int64) (Decoder, error) {
	start := func() (*broadcastStream, error) {
		config, p, e := asf.Open(src, size)
		if e != nil {
			return nil, packetError(e)
		}
		d, e := wma.Open(config)
		if e != nil {
			return nil, packetError(e)
		}
		b := newBroadcast(d.PCMFormat(), CodecWMA, ContainerASF)
		b.s.NominalBitrate = int64(binary.LittleEndian.Uint32(config[8:])) * 8
		align := p.CodecBlockBytes()
		var object []byte
		b.next = func(emit func([][]float32) error) error {
			if len(object) == 0 {
				var err error
				object, err = p.Next(context.Background())
				if err == io.EOF {
					if e := d.Drain(emit); e != nil {
						return packetError(e)
					}
					return io.EOF
				}
				if err != nil {
					return packetError(err)
				}
				if align == 0 || len(object) == 0 || len(object)%align != 0 {
					return ErrCorrupt
				}
			}
			block := object[:align]
			object = object[align:]
			return packetError(d.Decode(block, emit))
		}
		return b, nil
	}
	b, e := start()
	if e != nil {
		return nil, e
	}
	b.restart = start
	return &positioned{b, b.seek}, nil
}
