package cue

import (
	"io"
	"math"

	"github.com/YHQY-Dev/velora/v2/stream"
)

// Source is satisfied by a velora.SeekableDecoder.
type Source interface {
	io.Reader
	Format() stream.PCMFormat
	Info() stream.Info
	SeekFrame(int64) error
}

// Reader owns the source cursor while in use. Positions are track-relative.
type Reader struct {
	src                        Source
	start, frames, width, left int64
}

// Open positions src at INDEX 01 and bounds reads by the next track or EOF.
// The caller selects the file. An open-ended track needs a known duration.
func (t Track) Open(src Source) (*Reader, error) {
	if src == nil {
		return nil, ErrInvalid
	}
	f, total := src.Format(), src.Info().TotalFrames
	if total == -1 && t.End >= 0 {
		total = math.MaxInt64
	}
	start, end, err := t.Frames(f.SampleRate, total)
	if err != nil || f.Channels <= 0 || f.BitsPerSample <= 0 || f.BitsPerSample > 32 || f.BitsPerSample%8 != 0 {
		return nil, ErrInvalid
	}
	bytes := int64(f.BitsPerSample / 8)
	if int64(f.Channels) > math.MaxInt64/bytes/(end-start) {
		return nil, ErrInvalid
	}
	r := &Reader{src: src, start: start, frames: end - start, width: bytes * int64(f.Channels)}
	if err := r.SeekFrame(0); err != nil {
		return nil, err
	}
	return r, nil
}
func (r *Reader) Format() stream.PCMFormat { return r.src.Format() }
func (r *Reader) Info() stream.Info {
	info := r.src.Info()
	if r.start != 0 {
		info.TrimStart = -1
	}
	if r.start+r.frames != info.TotalFrames {
		info.TrimEnd = -1
	}
	info.TotalFrames = r.frames
	return info
}
func (r *Reader) SeekFrame(n int64) error {
	if n < 0 || n > r.frames {
		return ErrInvalid
	}
	r.left = 0 // a failed underlying seek may move the cursor
	if n != r.frames {
		if err := r.src.SeekFrame(r.start + n); err != nil {
			return err
		}
	}
	r.left = (r.frames - n) * r.width
	return nil
}
func (r *Reader) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > r.left {
		p = p[:r.left]
	}
	n, err := r.src.Read(p)
	r.left -= int64(n)
	if err == io.EOF && r.left > 0 {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}
