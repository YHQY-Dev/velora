package metadata

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// APEv2 size includes the footer but excludes the optional header.
func (r *reader) ape(end int64) error {
	if end < 32 {
		return nil
	}
	f, e := r.at(end-32, 32)
	if e != nil {
		return e
	}
	if string(f[:8]) != "APETAGEX" {
		return nil
	}
	if le.Uint32(f[8:]) != 2000 {
		return ErrUnsupported
	}
	size, count := int64(le.Uint32(f[12:])), le.Uint32(f[16:])
	if size < 32 || size > end || le.Uint32(f[20:])&0x60000000 != 0 {
		return ErrInvalid
	}
	if count > uint32(r.items) {
		return ErrLimit
	}
	b, e := r.at(end-size, size-32)
	if e != nil {
		return e
	}
	for ; count > 0; count-- {
		if len(b) < 11 {
			return ErrInvalid
		}
		n, kind := le.Uint32(b), le.Uint32(b[4:])>>1&3
		b = b[8:]
		i := bytes.IndexByte(b, 0)
		if i < 2 || i > 255 || int(n) < 0 || int64(n) > int64(len(b)-i-1) {
			return ErrInvalid
		}
		for _, c := range b[:i] {
			if c < 32 || c > 126 || c == '=' {
				return ErrInvalid
			}
		}
		key := string(b[:i])
		b = b[i+1:]
		v := b[:n]
		b = b[n:]
		switch kind {
		case 0:
			if !utf8.Valid(v) {
				return ErrInvalid
			}
			v, _, _ = bytes.Cut(v, []byte{0})
			r.set(key, string(v))
		case 1:
			if r.SkipPictures {
				continue
			}
			front := strings.EqualFold(key, "Cover Art (Front)")
			if front || strings.EqualFold(key, "Cover Art (Back)") {
				_, img, ok := bytes.Cut(v, []byte{0})
				if !ok {
					return ErrInvalid
				}
				mime := ""
				if bytes.HasPrefix(img, []byte("\xff\xd8\xff")) {
					mime = "image/jpeg"
				} else if bytes.HasPrefix(img, []byte("\x89PNG\r\n\x1a\n")) {
					mime = "image/png"
				}
				r.picture(mime, img, front)
			}
		case 3:
			return ErrInvalid
		}
	}
	if len(b) != 0 {
		return ErrInvalid
	}
	return nil
}
