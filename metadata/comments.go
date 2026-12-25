package metadata

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/ogg"
	"io"
	"strings"
)

func (r *reader) flac() error {
	for pos := int64(4); ; {
		h, e := r.at(pos, 4)
		if e != nil {
			return e
		}
		pos += 4
		n := int64(be.Uint32(h) & 0xffffff)
		if n > r.size-pos {
			return io.ErrUnexpectedEOF
		}
		kind := h[0] & 127
		if r.art != nil {
			if kind == 6 {
				if err := r.pictureBlock(pos, n); err != nil || r.front {
					return err
				}
			}
		} else if kind == 4 || kind == 6 && !r.SkipPictures {
			p, e := r.at(pos, n)
			if e != nil {
				return e
			}
			if kind == 4 {
				e = r.comments(p)
			} else {
				e = r.flacPicture(p)
			}
			if e != nil {
				return e
			}
		}
		if h[0] >= 128 {
			return nil
		}
		pos += n
	}
}
func (r *reader) ogg() error {
	if _, e := r.src.Seek(0, io.SeekStart); e != nil {
		return e
	}
	stream := ogg.New(io.LimitReader(r.src, maxBytes))
	first, e := stream.Next()
	if e != nil {
		return e
	}
	var tag string
	switch {
	case bytes.HasPrefix(first.Data, []byte("\x7fFLAC")):
		for {
			p, err := stream.Next()
			if err != nil {
				return err
			}
			if len(p.Data) < 4 || int(be.Uint32(p.Data)&0xffffff) != len(p.Data)-4 {
				return ErrInvalid
			}
			switch p.Data[0] & 127 {
			case 4:
				err = r.comments(p.Data[4:])
			case 6:
				err = r.flacPicture(p.Data[4:])
			}
			if err != nil || p.Data[0]&128 != 0 {
				return err
			}
		}
	case bytes.HasPrefix(first.Data, []byte("Speex   ")):
		if len(first.Data) < 80 || int64(le.Uint32(first.Data[32:])) != int64(len(first.Data)) {
			return ErrInvalid
		}
		tag = ""
	case bytes.HasPrefix(first.Data, []byte("OpusHead")):
		tag = "OpusTags"
	case bytes.HasPrefix(first.Data, []byte("\x01vorbis")):
		tag = "\x03vorbis"
	default:
		return ErrUnsupported
	}
	p, e := stream.Next()
	if e == io.EOF {
		return io.ErrUnexpectedEOF
	}
	if e != nil {
		return e
	}
	if !bytes.HasPrefix(p.Data, []byte(tag)) {
		return ErrInvalid
	}
	return r.comments(p.Data[len(tag):])
}

// lengthField consumes one bounded byte string. A zero length is valid.
func lengthField(b *[]byte, order binary.ByteOrder) ([]byte, bool) {
	p := *b
	if len(p) < 4 {
		return nil, false
	}
	n := int64(order.Uint32(p))
	if n > int64(len(p)-4) {
		return nil, false
	}
	*b = p[4+n:]
	return p[4 : 4+n], true
}
func (r *reader) comments(b []byte) error {
	if _, ok := lengthField(&b, le); !ok || len(b) < 4 {
		return ErrInvalid
	}
	count := le.Uint32(b)
	b = b[4:]
	if count > uint32(r.items) {
		return ErrLimit
	}
	r.items -= int(count)
	var legacy []byte
	var mime string
	for ; count != 0; count-- {
		entry, ok := lengthField(&b, le)
		if !ok {
			return ErrInvalid
		}
		k, v, ok := bytes.Cut(entry, []byte("="))
		if !ok {
			continue
		}
		key := strings.ToUpper(string(k))
		if r.SkipPictures && (key == "COVERART" || key == "COVERARTMIME" || key == "METADATA_BLOCK_PICTURE") {
			continue
		}
		switch key {
		case "COVERARTMIME":
			if mime == "" {
				mime = string(v)
			}
		case "COVERART":
			if len(legacy) == 0 {
				legacy = v
			}
		case "METADATA_BLOCK_PICTURE":
			raw, e := base64.StdEncoding.DecodeString(string(v))
			if e != nil {
				return ErrInvalid
			}
			if e = r.flacPicture(raw); e != nil {
				return e
			}
		default:
			r.set(key, string(v))
		}
	}
	// Prefer typed FLAC pictures over the older untyped Vorbis pair,
	// regardless of comment order.
	if len(legacy) > 0 && (len(r.Cover) == 0 || r.AllPictures) {
		raw, e := base64.StdEncoding.DecodeString(string(legacy))
		if e != nil {
			return ErrInvalid
		}
		r.picture(mime, raw, false)
	}
	return nil
}
func (r *reader) flacPicture(b []byte) error {
	if len(b) < 4 {
		return ErrInvalid
	}
	front := be.Uint32(b) == 3
	b = b[4:]
	mime, ok := lengthField(&b, be)
	if !ok {
		return ErrInvalid
	}
	if _, ok = lengthField(&b, be); !ok || len(b) < 16 {
		return ErrInvalid
	}
	b = b[16:]
	data, ok := lengthField(&b, be)
	if !ok {
		return ErrInvalid
	}
	r.picture(string(mime), data, front)
	return nil
}
