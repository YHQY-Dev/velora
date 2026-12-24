// Package stream describes decoded PCM independently of file readers.
package stream

import "time"

type Codec string
type Container string

// PCMFormat describes interleaved samples. Eight-bit PCM is unsigned;
// wider samples are signed little-endian integers.
type PCMFormat struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
}

// Info describes the source, not the chosen output representation.
// BitsPerSample is zero for lossy streams; TotalFrames is -1 if unknown.
type Info struct {
	Codec                               Codec
	Container                           Container
	SampleRate, Channels, BitsPerSample int
	TotalFrames                         int64
	Layout                              ChannelLayout
	// SourceRate is the coded clock (AAC core or DSD bit rate); zero if unknown.
	SourceRate int
	// TrimStart and TrimEnd describe already removed frames; -1 if unknown.
	TrimStart, TrimEnd int64
	// Bit rates are bits per second. Zero means not signalled or unknown.
	NominalBitrate, AverageBitrate int64
}

// Duration reports playable time when known and representable, rounded down.
func (s Info) Duration() (time.Duration, bool) {
	r := int64(s.SampleRate)
	if r <= 0 || s.TotalFrames < 0 {
		return 0, false
	}
	sec, rem := s.TotalFrames/r, s.TotalFrames%r
	const max = 1<<63 - 1
	if sec > max/int64(time.Second) || r > 1<<32 {
		return 0, false
	}
	ns := time.Duration(sec)*time.Second + time.Duration(rem*int64(time.Second)/r)
	if ns < 0 {
		return 0, false
	}
	return ns, true
}
