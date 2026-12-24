package packets

// Mapping describes family 1 in Vorbis speaker order. Map entries index
// decoded channels (coupled streams first); 255 denotes silence.
type Mapping struct {
	Streams, Coupled int
	Map              [8]byte
}

func (d *Opus) Mapping() (Mapping, bool) {
	if d.layout == nil {
		return Mapping{}, false
	}
	return *d.layout, true
}
func delimited(p []byte, original, count, prior int, used *int) ([]byte, bool) {
	if len(p) == 0 {
		return nil, false
	}
	n := int(p[0])
	p = p[1:]
	if n >= 252 {
		if len(p) == 0 {
			return nil, false
		}
		n += 4 * int(p[0])
		p = p[1:]
	}
	size := prior + count*n
	if size > len(p) {
		return nil, false
	}
	*used = original - len(p) + size
	return p[:size], true
}

// StreamFrames splits one constituent stream, returning its TOC, frames
// and the remaining packet bytes. Pass last for the final stream only.
func StreamFrames(data []byte, last bool, dst [][]byte) (byte, [][]byte, []byte, error) {
	var frames [48][]byte
	length := len(data)
	var used *int
	if !last {
		used = &length
	}
	if parseOpus(data, &frames, used) == 0 {
		return 0, dst, nil, ErrInvalid
	}
	for _, f := range frames {
		if f == nil {
			break
		}
		dst = append(dst, f)
	}
	return data[0], dst, data[length:], nil
}
