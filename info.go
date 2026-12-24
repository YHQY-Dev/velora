package velora

import (
	"errors"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"io"
	"time"
)

// Match categories with errors.Is. Truncation retains io.ErrUnexpectedEOF identity.
var (
	ErrCorrupt     = fault.Corrupt
	ErrUnsupported = fault.Unsupported
	ErrTruncated   = io.ErrUnexpectedEOF
	ErrNotSeekable = errors.New("velora: seeking unavailable")
)

type Codec string
type Container string

const (
	CodecPCM      Codec     = "pcm"
	CodecFLAC     Codec     = "flac"
	CodecMP3      Codec     = "mp3"
	CodecAAC      Codec     = "aac"
	CodecVorbis   Codec     = "vorbis"
	CodecOpus     Codec     = "opus"
	ContainerWAVE Container = "wave"
	ContainerFLAC Container = "flac"
	ContainerMP3  Container = "mp3"
	ContainerADTS Container = "adts"
	ContainerM4A  Container = "m4a"
	ContainerOgg  Container = "ogg"
	ContainerWebM Container = "webm"
)

// StreamInfo describes the source, not the chosen output representation.
// BitsPerSample is zero for lossy streams; TotalFrames is -1 if unknown.
type StreamInfo struct {
	Codec                               Codec
	Container                           Container
	SampleRate, Channels, BitsPerSample int
	TotalFrames                         int64
}

// Duration reports playable time when known and representable, rounded down.
func (s StreamInfo) Duration() (time.Duration, bool) {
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
func info(c Codec, k Container, f PCMFormat, n int64) StreamInfo {
	depth := 0
	switch c {
	case CodecPCM, CodecFLAC, CodecAPE, CodecWavPack, CodecALAC, CodecTTA, CodecTAK:
		depth = f.BitsPerSample
	}
	return StreamInfo{c, k, f.SampleRate, f.Channels, depth, n}
}
func (d *waveReader) Info() StreamInfo {
	f := d.Format()
	if d.fp != nil {
		f.BitsPerSample = d.fp.width * 8
	}
	return info(CodecPCM, ContainerWAVE, f, d.frames)
}
func (d flacStream) Info() StreamInfo {
	f := d.Format()
	f.BitsPerSample = d.r.Depth
	return info(CodecFLAC, ContainerFLAC, f, d.r.TotalFrames())
}
func (d mp3Stream) Info() StreamInfo {
	return info(CodecMP3, ContainerMP3, d.Format(), d.r.TotalFrames())
}
func (d floatMP3) Info() StreamInfo { return mp3Stream{d.r}.Info() }
func (d *oggStream) Info() StreamInfo {
	if fl, ok := d.link.Reader.(*oggLossless); ok {
		f := d.Format()
		f.BitsPerSample = fl.r.Depth
		return info(CodecFLAC, ContainerOgg, f, -1)
	}
	c := CodecVorbis
	switch d.link.Reader.(type) {
	case *opus.Decoder, *opus.Multi:
		c = CodecOpus
	}
	if d.src == nil {
		return info(c, ContainerWebM, d.Format(), -1)
	}
	return info(c, ContainerOgg, d.Format(), -1)
}
func (d *aacStream) Info() StreamInfo {
	n := d.source.Frames
	if d.he != nil && !d.source.DownsampledSBR() {
		n *= 2
	}
	if n == 0 {
		n = -1
	}
	return info(CodecAAC, d.container, d.Format(), n)
}

// SeekFrame works on either decoder family. A failed seek can move the cursor.
func SeekFrame(d interface{ Info() StreamInfo }, frame int64) error {
	if s, ok := d.(interface{ SeekFrame(int64) error }); ok {
		return s.SeekFrame(frame)
	}
	return ErrNotSeekable
}
