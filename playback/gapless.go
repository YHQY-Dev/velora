package playback

import (
	"github.com/YHQY-Dev/velora"
	"io"
)

// NewGapless shares one resampling clock and filter across consecutive
// tracks. All decoders must have the same input rate and channel layout;
// only the channel count can be checked. Decoders handle codec-specific
// delay and padding. Callers retain ownership of all inputs.
func NewGapless(tracks []velora.FloatDecoder, rate int, matrix [][]float64, gain float64) (*Output, error) {
	if len(tracks) == 0 || tracks[0] == nil {
		return nil, ErrFormat
	}
	f := tracks[0].Info()
	for _, d := range tracks[1:] {
		if d == nil {
			return nil, ErrFormat
		}
		i := d.Info()
		if i.SampleRate != f.SampleRate || i.Channels != f.Channels {
			return nil, ErrFormat
		}
	}
	a := &album{tracks: append([]velora.FloatDecoder(nil), tracks...), format: velora.StreamInfo{Channels: f.Channels, SampleRate: f.SampleRate, TotalFrames: -1}}
	return New(a, rate, matrix, gain)
}

type album struct {
	tracks  []velora.FloatDecoder
	format  velora.StreamInfo
	partial int
}

func (a *album) Info() velora.StreamInfo { return a.format }
func (a *album) Read(p []float32) (int, error) {
	for len(a.tracks) > 0 {
		n, e := a.tracks[0].Read(p)
		a.partial = (a.partial + n) % a.format.Channels
		if e != io.EOF {
			return n, e
		}
		if a.partial != 0 {
			return n, io.ErrUnexpectedEOF
		}
		a.tracks[0] = nil
		a.tracks = a.tracks[1:]
		if n > 0 {
			return n, nil
		}
	}
	return 0, io.EOF
}
