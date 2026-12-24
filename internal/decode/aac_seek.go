package decode

import (
	"io"
	"math"

	"github.com/YHQY-Dev/velora/v2/internal/scan"
	"github.com/YHQY-Dev/velora/v2/packets"
)

type seekAAC struct {
	*aacStream
	reset    func() (*packets.Audio, error)
	s        io.Seeker
	index    seekIndex
	position int64
}

func (d *seekAAC) Read(p []byte) (int, error) {
	n, e := d.aacStream.Read(p)
	d.position += int64(n)
	if n > 0 && len(d.pending) == 0 {
		d.recordPoint()
	}
	return n, e
}
func (d *seekAAC) recordPoint() {
	if d.index.due(d.position, d.Format()) {
		// A drained unit needs no payload copy: Next always overwrites it.
		restoreCursor, left := d.source.Checkpoint(), d.left
		restore := d.codec.Checkpoint()
		d.index.add(d.position, d.s, func() {
			restore()
			restoreCursor()
			d.left = left
			d.skip, d.pending, d.err = 0, nil, nil
			d.prepared = false
		})
	}
}
func (d *seekAAC) SeekFrame(n int64) error {
	if n < 0 || n > math.MaxInt64/int64(d.Format().Channels*d.Format().BitsPerSample/8) || d.source.Frames != 0 && n > d.Info().TotalFrames {
		return ErrFrameRange
	}
	target := n * int64(d.Format().BitsPerSample/8*d.Format().Channels)
	if point := d.index.before(target); point != nil && (target < d.position || d.err != nil || point.position > d.position) {
		if err := point.resume(d.s); err != nil {
			return err
		}
		d.position = point.position
	} else if target < d.position || d.err != nil {
		next, err := d.reset()
		if err != nil {
			return err
		}
		if err = d.init(next); err != nil {
			return err
		}
		d.position = 0
	}
	// Only the preceding LC unit contributes overlap to the target.
	// Parse earlier spectra for exact noise history without doing IMDCT.
	width := int64(d.Format().Channels * d.Format().BitsPerSample / 8)
	if delta := target - d.position; delta < int64(len(d.pending)) {
		d.pending = d.pending[delta:]
		d.position = target
		return nil
	}
	d.position += int64(len(d.pending))
	d.pending = nil
	if cursor, ok := d.s.(*scan.Cursor); ok && (target-d.position)/width >= 8*int64(d.Format().SampleRate) {
		cursor.Enable()
	}
	if d.he != nil && len(d.pending) == 0 {
		block := int64(len(d.he) / 4)
		for d.skip >= block || target-d.position >= (block-d.skip)*width {
			if !d.prepared {
				unit, e := d.source.Next()
				if e == nil {
					e = d.codec.Prepare(unit)
				}
				if e != nil {
					d.err = e
					if e == io.EOF {
						return ErrFrameRange
					}
					return e
				}
			}
			d.prepared = false
			if e := d.codec.Output(nil, false); e != nil {
				d.err = e
				return e
			}
			if d.skip >= block {
				d.skip -= block
				continue
			}
			frames := block - d.skip
			d.skip = 0
			d.position += frames * width
			if d.left >= 0 {
				d.left -= frames
			}
			d.recordPoint()
		}
	}
	for d.he == nil && len(d.pending) == 0 && (d.skip >= 2048 || target-d.position >= (2048-d.skip)*width) {
		if !d.prepared {
			unit, e := d.source.Next()
			if e == io.EOF {
				d.err = e
				return ErrFrameRange
			}
			if e == nil {
				e = d.codec.SkipLC(unit)
			}
			if e != nil {
				d.err = e
				return e
			}
		}
		d.prepared = false
		if d.skip >= 1024 {
			d.skip -= 1024
			continue
		}
		frames := 1024 - d.skip
		d.skip = 0
		d.position += frames * width
		if d.left >= 0 {
			d.left -= frames
		}
		// LC checkpoints replay the last compressed unit on restore. A large
		// unit would require synthesized overlap, unavailable during SkipLC.
		if d.codec.CanReplay() {
			d.recordPoint()
		}
	}
	_, err := io.CopyN(io.Discard, d, target-d.position)
	if err == io.EOF {
		return ErrFrameRange
	}
	return err
}
