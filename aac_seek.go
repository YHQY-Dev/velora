package velora

import (
	"io"

	"github.com/YHQY-Dev/velora/packets"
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
	if n > 0 && len(d.pending) == 0 && d.index.due(d.position, d.Format()) {
		// A drained unit needs no payload copy: Next always overwrites it.
		restoreCursor, left := d.source.Checkpoint(), d.left
		restore := d.codec.Checkpoint()
		d.index.add(d.position, d.s, func() {
			restore()
			restoreCursor()
			d.left = left
			d.skip, d.pending, d.err = 0, nil, nil
		})
	}
	return n, e
}
func (d *seekAAC) SeekFrame(n int64) error {
	if n < 0 || n >= 1<<60 || d.source.Frames != 0 && n > d.source.Frames {
		return ErrFrameRange
	}
	target := n * int64(d.Format().BitsPerSample/8*d.source.Channels)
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
	_, err := io.CopyN(io.Discard, d, target-d.position)
	if err == io.EOF {
		return ErrFrameRange
	}
	return err
}
