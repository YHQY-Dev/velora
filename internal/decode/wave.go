package decode

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
	"math/bits"
)

var (
	ErrInvalidWAVE     = fault.Invalid("velora: invalid WAVE structure")
	ErrUnsupportedWAVE = fault.Feature("velora: unsupported WAVE encoding")
)

// waveReader streams the first data chunk without reading its padding or
// trailing metadata. The caller owns the underlying reader.
type waveReader struct {
	frames int64
	layout ChannelLayout
	format PCMFormat
	data   io.LimitedReader
	fp     *waveFloat
}

func (r *waveReader) Format() PCMFormat { return r.format }

// Read returns raw PCM bytes. A short source ends with io.ErrUnexpectedEOF.
func (r *waveReader) Read(p []byte) (int, error) {
	if r.fp != nil {
		return r.fp.read(&r.data, p)
	}
	n, err := r.data.Read(p)
	if err == io.EOF && r.data.N > 0 {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// OpenWAVE accepts RIFF and RF64. IEEE float input is returned as saturated
// signed 32-bit PCM. Use OpenFloat32 for unclipped samples.
// The returned decoder implements SeekableDecoder for seekable sources.
func OpenWAVE(src io.Reader) (Decoder, error) { return openWAVE(src, src) }

func openWAVE(src, original io.Reader) (Decoder, error) {
	state := &struct {
		waveReader
		header [32]byte
	}{}
	header := state.header[:]
	r := &state.waveReader
	if err := readHeader(src, header[:12]); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	remaining := int64(le.Uint32(header[4:])) - 4 // exclude the WAVE form type
	rf := string(header[:4]) == "RF64"
	if (!rf && string(header[:4]) != "RIFF") || string(header[8:12]) != "WAVE" || remaining < 0 {
		return nil, ErrInvalidWAVE
	}
	var dataSize, samples int64
	if rf {
		if remaining != 0xffffffff-4 {
			return nil, ErrInvalidWAVE
		}
		if err := readHeader(src, header[:8]); err != nil {
			return nil, err
		}
		if string(header[:4]) != "ds64" || le.Uint32(header[4:]) < 28 {
			return nil, ErrInvalidWAVE
		}
		sz := int64(le.Uint32(header[4:]))
		sz += sz & 1
		if err := readHeader(src, header[:28]); err != nil {
			return nil, err
		}
		total := int64(le.Uint64(header))
		dataSize = int64(le.Uint64(header[8:]))
		samples = int64(le.Uint64(header[16:]))
		if total < 12+sz || dataSize < 0 || samples < 0 || int64(le.Uint32(header[24:]))*12 > sz-28 {
			return nil, ErrInvalidWAVE
		}
		remaining = total - 12 - sz
		if _, err := io.CopyN(io.Discard, src, sz-28); err != nil {
			return nil, err
		}
	}
	var format PCMFormat
	var law Codec
	var adpcm *adpcmReader
	var fact int64
	for remaining >= 8 {
		if err := readHeader(src, header[:8]); err != nil {
			return nil, err
		}
		remaining -= 8
		size := int64(le.Uint32(header[4:]))
		if rf && size == 0xffffffff {
			if string(header[:4]) != "data" {
				return nil, ErrUnsupportedWAVE
			}
			size = dataSize
		}
		if size > remaining {
			return nil, ErrInvalidWAVE
		}
		padded := size + (size & 1)
		if padded > remaining {
			return nil, ErrInvalidWAVE
		}
		remaining -= padded
		switch string(header[:4]) {
		case "fmt ":
			if format.Channels != 0 || size < 16 {
				return nil, ErrInvalidWAVE
			}
			if err := readHeader(src, header[:16]); err != nil {
				return nil, err
			}
			fields := [16]byte(header[:16])
			r.layout = basicLayout(int(le.Uint16(fields[2:])))
			if le.Uint16(fields[:]) == 0xfffe {
				if size < 40 {
					return nil, ErrInvalidWAVE
				}
				if err := readHeader(src, header[:24]); err != nil {
					return nil, err
				}
				if err := validateExtension(fields, header[:24], size); err != nil {
					return nil, err
				}
				r.layout = ChannelLayout(le.Uint32(header[4:]))
				if !r.layout.Valid(int(le.Uint16(fields[2:]))) {
					r.layout = 0
				}
				le.PutUint16(fields[:], le.Uint16(header[8:]))
				padded -= 24
			}
			switch le.Uint16(fields[:]) {
			case 2, 0x11:
				if size < 20 || le.Uint16(fields[14:]) != 4 {
					return nil, ErrInvalidWAVE
				}
				if err := readHeader(src, header[:4]); err != nil {
					return nil, err
				}
				extra := int64(le.Uint16(header))
				if extra < 2 || extra > size-18 {
					return nil, ErrInvalidWAVE
				}
				format = PCMFormat{SampleRate: int(le.Uint32(fields[4:])), Channels: int(le.Uint16(fields[2:])), BitsPerSample: 16}
				if format.Channels == 0 {
					return nil, ErrInvalidWAVE
				}
				adpcm = &adpcmReader{codec: CodecIMA, format: format, block: int(le.Uint16(fields[12:])), span: int(le.Uint16(header[2:]))}
				padded -= 20
				if le.Uint16(fields[:]) == 2 {
					adpcm.codec = CodecMSADPCM
					n, err := adpcm.readCoefficients(src, extra)
					if err != nil {
						return nil, err
					}
					padded -= n
				}
			case 6, 7:
				law = CodecALaw
				if fields[0] == 7 {
					law = CodecMuLaw
				}
				if le.Uint16(fields[14:]) != 8 {
					return nil, ErrInvalidWAVE
				}
				le.PutUint16(fields[:], 1)
			}
			if adpcm != nil {
				break
			}
			var err error
			if le.Uint16(fields[:]) == 3 {
				r.fp = &waveFloat{width: int(le.Uint16(fields[14:])) / 8}
			}
			format, err = parsePCM(fields)
			if err != nil {
				return nil, err
			}
			padded -= 16
		case "fact":
			if size >= 4 {
				if err := readHeader(src, header[:4]); err != nil {
					return nil, err
				}
				fact = int64(le.Uint32(header))
				padded -= 4
			}
		case "data":
			if rf && size != dataSize {
				return nil, ErrInvalidWAVE
			}
			if adpcm != nil {
				if rf && samples != 0 {
					fact = samples
				}
				return adpcm.open(src, original, size, fact)
			}
			if format.Channels == 0 || size%int64(format.Channels*format.BitsPerSample/8) != 0 {
				return nil, ErrInvalidWAVE
			}
			r.format = format
			if r.fp != nil {
				r.format.BitsPerSample = 32
			}
			r.data = io.LimitedReader{R: src, N: size}
			r.frames = size / int64(format.Channels*format.BitsPerSample/8)
			if rf && samples != 0 && samples != r.frames {
				return nil, ErrInvalidWAVE
			}
			if law != "" {
				return openLaw(src, original, ContainerWAVE, format, size, law)
			}
			s, base := seekOrigin(original)
			if s == nil {
				return r, nil
			}
			width := int64(format.Channels * format.BitsPerSample / 8)
			return &positioned{Decoder: r, seek: func(frame int64) error {
				if frame < 0 || frame > size/width || base+frame*width < base {
					return ErrFrameRange
				}
				if _, err := s.Seek(base+frame*width, io.SeekStart); err != nil {
					return err
				}
				if r.fp != nil {
					r.fp.pending = nil
				}
				r.data = io.LimitedReader{R: s, N: size - frame*width}
				return nil
			}}, nil
		}
		if padded > 0 && padded <= int64(len(header)) {
			if err := readHeader(src, header[:padded]); err != nil {
				return nil, err
			}
		} else if padded > 0 {
			if _, err := io.CopyN(io.Discard, src, padded); err != nil {
				if err == io.EOF {
					err = io.ErrUnexpectedEOF
				}
				return nil, err
			}
		}
	}
	return nil, ErrInvalidWAVE
}

// WAVEFORMATEXTENSIBLE retains the container width and encoded channel order.
// A zero speaker mask leaves the layout unspecified.
func validateExtension(fields [16]byte, ext []byte, size int64) error {
	le := binary.LittleEndian
	extra := int64(le.Uint16(ext))
	if extra < 22 || extra > size-18 {
		return ErrInvalidWAVE
	}
	const pcmGUID = "\x01\x00\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71"
	if string(ext[8:24]) != pcmGUID && !(ext[8] == 3 && string(ext[9:24]) == pcmGUID[1:]) {
		return ErrUnsupportedWAVE
	}
	if le.Uint16(ext[2:]) > le.Uint16(fields[14:]) {
		return ErrInvalidWAVE
	}
	if mask := le.Uint32(ext[4:]); mask != 0 && bits.OnesCount32(mask) != int(le.Uint16(fields[2:])) {
		return ErrInvalidWAVE
	}
	return nil
}

func parsePCM(fields [16]byte) (PCMFormat, error) {
	le := binary.LittleEndian
	bits := int(le.Uint16(fields[14:]))
	if le.Uint16(fields[:]) == 3 {
		if bits != 32 && bits != 64 {
			return PCMFormat{}, ErrUnsupportedWAVE
		}
	} else if le.Uint16(fields[:]) != 1 || (bits != 8 && bits != 16 && bits != 24 && bits != 32) {
		return PCMFormat{}, ErrUnsupportedWAVE
	}
	channels := int(le.Uint16(fields[2:]))
	rate := uint64(le.Uint32(fields[4:]))
	width := uint64(channels * bits / 8)
	if channels == 0 || rate == 0 || int(rate) <= 0 || width != uint64(le.Uint16(fields[12:])) || rate*width != uint64(le.Uint32(fields[8:])) {
		return PCMFormat{}, ErrInvalidWAVE
	}
	return PCMFormat{SampleRate: int(rate), Channels: channels, BitsPerSample: bits}, nil
}
