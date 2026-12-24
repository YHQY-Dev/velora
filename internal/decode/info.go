package decode

import (
	"errors"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"github.com/YHQY-Dev/velora/v2/stream"
	"io"
)

// Match categories with errors.Is. Truncation retains io.ErrUnexpectedEOF identity.
var (
	ErrCorrupt     = fault.Corrupt
	ErrUnsupported = fault.Unsupported
	ErrTruncated   = io.ErrUnexpectedEOF
	ErrNotSeekable = errors.New("velora: seeking unavailable")
)

type Codec = stream.Codec
type Container = stream.Container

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

type StreamInfo = stream.Info

func info(c Codec, k Container, f PCMFormat, n int64) StreamInfo {
	depth := 0
	switch c {
	case CodecPCM, CodecFLAC, CodecAPE, CodecWavPack, CodecALAC, CodecTTA, CodecTAK:
		depth = f.BitsPerSample
	}
	s := StreamInfo{Codec: c, Container: k, SampleRate: f.SampleRate, Channels: f.Channels, BitsPerSample: depth, TotalFrames: n, Layout: layout(c, f.Channels), SourceRate: f.SampleRate, TrimStart: -1, TrimEnd: -1}
	if c == CodecPCM {
		s.TrimStart, s.TrimEnd = 0, 0
		s.NominalBitrate = int64(f.SampleRate) * int64(f.Channels) * int64(depth)
		s.AverageBitrate = s.NominalBitrate
	}
	return s
}
func (d *waveReader) Info() StreamInfo {
	f := d.Format()
	if d.fp != nil {
		f.BitsPerSample = d.fp.width * 8
	}
	s := info(CodecPCM, ContainerWAVE, f, d.frames)
	s.Layout = d.layout
	return s
}
func (d flacStream) Info() StreamInfo {
	f := d.Format()
	f.BitsPerSample = d.r.Depth
	return info(CodecFLAC, ContainerFLAC, f, d.r.TotalFrames())
}
func (d mp3Stream) Info() StreamInfo {
	s := info(CodecMP3, ContainerMP3, d.Format(), d.r.TotalFrames())
	m := d.r.Info
	if m.Gapless {
		s.TrimStart, s.TrimEnd = int64(m.EncoderDelay), int64(m.EndPadding)
	}
	if m.Frames != 0 && m.Bytes != 0 {
		samples := int64(1152)
		if s.SampleRate < 32000 {
			samples = 576
		}
		s.AverageBitrate = int64(m.Bytes) * 8 * int64(s.SampleRate) / (int64(m.Frames) * samples)
	}
	return s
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
	k := ContainerOgg
	if d.src == nil {
		k = ContainerWebM
		if d.matroska {
			k = ContainerMatroska
		}
	}
	s := info(c, k, d.Format(), -1)
	if p, ok := d.link.Reader.(interface{ PreSkip() uint16 }); ok {
		s.TrimStart = int64(p.PreSkip())
	}
	return s
}
func (d *aacStream) Info() StreamInfo {
	n := d.source.Frames
	if d.he != nil && !d.source.DownsampledSBR() {
		n *= 2
	}
	if n == 0 {
		n = -1
	}
	s := info(CodecAAC, d.container, d.Format(), n)
	s.SourceRate = d.source.SampleRate
	if d.container == ContainerM4A {
		s.TrimStart = d.source.Priming * int64(s.SampleRate/s.SourceRate)
	}
	return s
}
