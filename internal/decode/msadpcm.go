package decode

import (
	"encoding/binary"
	"io"
)

const CodecMSADPCM Codec = "adpcm_ms"

func (d *adpcmReader) readCoefficients(src io.Reader, extra int64) (int64, error) {
	if extra < 4 {
		return 0, ErrInvalidWAVE
	}
	var raw [256 * 4]byte
	if err := readHeader(src, raw[:2]); err != nil {
		return 0, err
	}
	le := binary.LittleEndian
	count := int(le.Uint16(raw[:]))
	if count == 0 || count > 256 || int64(4+4*count) > extra {
		return 0, ErrInvalidWAVE
	}
	if err := readHeader(src, raw[:4*count]); err != nil {
		return 0, err
	}
	d.coefficients = make([][2]int16, count)
	for i := range d.coefficients {
		d.coefficients[i] = [2]int16{int16(le.Uint16(raw[4*i:])), int16(le.Uint16(raw[4*i+2:]))}
	}
	return int64(2 + 4*count), nil
}

var msAdapt = [16]int64{230, 230, 230, 230, 307, 409, 512, 614, 768, 614, 512, 409, 307, 230, 230, 230}

type msState struct{ a, b, delta, recent, older int64 }

func (s *msState) sample(code byte) uint16 {
	// Predictor division truncates toward zero, including negative samples.
	x := (s.recent*s.a+s.older*s.b)/256 + int64(int8(code<<4)>>4)*s.delta
	if x > 32767 {
		x = 32767
	} else if x < -32768 {
		x = -32768
	}
	s.older, s.recent = s.recent, x
	s.delta = s.delta * msAdapt[code] / 256
	if s.delta < 16 {
		s.delta = 16
	} else if s.delta > 1<<30 {
		s.delta = 1 << 30
	}
	return uint16(x)
}
func (d *adpcmReader) decodeMS(b []byte) error {
	ch := d.format.Channels
	le := binary.LittleEndian
	var states [2]msState
	for c := 0; c < ch; c++ {
		if int(b[c]) >= len(d.coefficients) {
			return ErrInvalidWAVE
		}
		pair := d.coefficients[b[c]]
		delta := le.Uint16(b[ch+2*c:])
		recent := le.Uint16(b[3*ch+2*c:])
		older := le.Uint16(b[5*ch+2*c:])
		states[c] = msState{int64(pair[0]), int64(pair[1]), int64(delta), int64(int16(recent)), int64(int16(older))}
		le.PutUint16(d.pcm[2*c:], older)
		le.PutUint16(d.pcm[2*(ch+c):], recent)
	}
	// Mono stores two consecutive samples, stereo one left/right pair.
	out := d.pcm[4*ch:]
	for _, v := range b[7*ch:] {
		le.PutUint16(out, states[0].sample(v>>4))
		le.PutUint16(out[2:], states[ch-1].sample(v&15))
		out = out[4:]
	}
	return nil
}
