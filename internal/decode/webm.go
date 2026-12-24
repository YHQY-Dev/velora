package decode

import (
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"github.com/YHQY-Dev/velora/v2/internal/vorbis"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
	"github.com/YHQY-Dev/velora/v2/packets"
	"io"
)

// OpenWebM decodes the first Opus or Vorbis audio track. The input is borrowed.
func OpenWebM(src io.ReaderAt, size int64) (Decoder, error) {
	return openWebM(src, size, -1)
}
func openWebM(src io.ReaderAt, size int64, index int) (Decoder, error) {
	if src == nil || size < 4 {
		return nil, ErrUnknownFormat
	}
	s := io.NewSectionReader(src, 0, size)
	r, e := webm.OpenTrack(s, size, index)
	if e != nil {
		return nil, e
	}
	link, e := decodeWebM(r, s, size, index)
	if e != nil {
		return nil, e
	}
	d := &seekOgg{oggStream: &oggStream{link: link, matroska: r.Matroska}, s: s, webmTrack: index}
	d.startLink()
	return d, nil
}
func webmLink(src io.ReaderAt, size int64, index int) (*oggLink, error) {
	r, e := webm.OpenTrack(src, size, index)
	if e != nil {
		return nil, e
	}
	return decodeWebM(r, src, size, index)
}
func decodeWebM(r *webm.Reader, src io.ReaderAt, size int64, index int) (*oggLink, error) {
	if r.Codec == "A_OPUS" {
		p, e := packets.OpenWebMOpusTrack(src, size, index)
		if e != nil {
			return nil, e
		}
		if m, ok := p.Mapping(); ok {
			return &oggLink{opus.NewMulti(p, m), 48000, p.Channels}, nil
		}
		return &oggLink{opus.New(p), 48000, p.Channels}, nil
	}
	v, e := vorbis.Open(r, r.Private)
	if e != nil {
		return nil, e
	}
	return &oggLink{v, v.Rate, v.Channels}, nil
}
