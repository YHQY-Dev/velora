package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/alac"
	"github.com/YHQY-Dev/velora/v2/packets"
	"io"
)

const CodecALAC Codec = "alac"

type losslessTrack struct {
	original, cur packets.Audio
	work          []int64
	buf, pending  []byte
	frame, left   int64
	err           error
}

func (d *losslessTrack) Format() PCMFormat {
	return PCMFormat{SampleRate: d.original.SampleRate, Channels: d.original.Channels, BitsPerSample: d.original.ALAC.Depth}
}
func (d *losslessTrack) Info() StreamInfo {
	f := d.Format()
	s := info(CodecALAC, ContainerM4A, f, d.original.Frames)
	s.TrimStart = d.original.Priming
	s.TrimEnd = d.original.ALAC.Samples - s.TrimStart - s.TotalFrames
	return s
}
func openLossless(p *packets.Audio) (Decoder, error) {
	n := p.ALAC.Block * p.Channels
	scratch := n
	if p.Channels > 2 {
		scratch = 2 * p.ALAC.Block
	}
	d := &losslessTrack{original: *p, work: make([]int64, scratch), buf: make([]byte, n*(p.ALAC.Depth/8))}
	d.seek(0)
	return &positioned{Decoder: d, seek: d.seek}, nil
}
func (d *losslessTrack) seek(n int64) error {
	if n < 0 || n > d.original.Frames {
		return ErrFrameRange
	}
	d.cur = d.original
	d.frame = n + d.original.Priming
	d.left = d.original.Frames - n
	d.err = nil
	d.pending = nil
	d.cur.SkipBlocks(int(d.frame / int64(d.cur.ALAC.Block)))
	return nil
}
func (d *losslessTrack) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(d.pending) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.left == 0 {
			return 0, io.EOF
		}
		a := d.cur.ALAC
		block := int64(a.Block)
		off := d.frame % block
		n := a.Samples - d.frame + off
		if n > block {
			n = block
		}
		unit, e := d.cur.Next()
		if e == nil {
			e = alac.Decode(unit, d.buf, a, d.cur.Channels, int(n), d.work)
		}
		if e != nil {
			if e == io.EOF {
				e = io.ErrUnexpectedEOF
			}
			d.err = e
			return 0, e
		}
		if n-off > d.left {
			n = off + d.left
		}
		width := int64(d.cur.Channels * a.Depth / 8)
		d.pending = d.buf[off*width : n*width]
		d.frame += n - off
		d.left -= n - off
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
