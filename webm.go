package velora

import (
	"github.com/YHQY-Dev/velora/v2/internal/opus"
	"github.com/YHQY-Dev/velora/v2/internal/vorbis"
	"github.com/YHQY-Dev/velora/v2/internal/webm"
	"github.com/YHQY-Dev/velora/v2/packets"
	"io"
)

// OpenWebM decodes the first Opus or Vorbis audio track. The input is borrowed.
func OpenWebM(src io.ReaderAt, size int64) (Decoder, error) {
	if src == nil || size < 4 {
		return nil, ErrUnknownFormat
	}
	s := io.NewSectionReader(src, 0, size)
	link, e := webmLink(s, size)
	if e != nil {
		return nil, e
	}
	d := &seekOgg{oggStream: &oggStream{link: link}, s: s}
	d.startLink()
	return d, nil
}
func webmLink(src io.ReaderAt, size int64) (*oggLink, error) {
	r, e := webm.Open(src, size)
	if e != nil {
		return nil, e
	}
	if r.Codec == "A_OPUS" {
		p, e := packets.OpenWebMOpus(src, size)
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
