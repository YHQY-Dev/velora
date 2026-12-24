package decode

import (
	"encoding/binary"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"io"
	"math"
)

const (
	ContainerAU     Container = "au"
	ContainerCAF    Container = "caf"
	ContainerWave64 Container = "wave64"
)

var errPCMHeader = fault.Invalid("velora: invalid PCM container")
var errPCMEncoding = fault.Feature("velora: unsupported PCM encoding or layout")

func pcmPayload(src, original io.Reader, k Container, f PCMFormat, little bool, n int64) (Decoder, error) {
	if f.SampleRate <= 0 || f.SampleRate > math.MaxInt32 || f.Channels <= 0 || f.Channels > 65535 {
		return nil, errPCMHeader
	}
	width := int64(f.Channels * f.BitsPerSample / 8)
	if n == -1 && (k == ContainerAU || k == ContainerCAF) {
		// The final payload continues to EOF. Do not scan a live source or
		// advertise random access without a validated frame count.
		return &integerPCM{src: src, format: f, info: info(CodecPCM, k, f, -1), little: little, left: -1}, nil
	}
	if n < 0 || n%width != 0 {
		return nil, errPCMHeader
	}
	d := &integerPCM{src: src, format: f, info: info(CodecPCM, k, f, n/width), little: little, unsigned8: k == ContainerWave64}
	return d.start(original, n), nil
}

func openAU(src, original io.Reader) (Decoder, error) {
	var h [20]byte
	if e := readHeader(src, h[:]); e != nil {
		return nil, e
	}
	u := binary.BigEndian.Uint32
	offset, n, enc := int64(u(h[:])), u(h[4:]), u(h[8:])
	if offset < 24 {
		return nil, errPCMHeader
	}
	if enc < 1 || enc > 5 && enc != 27 {
		return nil, errPCMEncoding
	}
	if e := skipPCM(src, offset-24); e != nil {
		return nil, e
	}
	size := int64(n)
	if n == math.MaxUint32 {
		size = -1
	}
	if enc == 1 || enc == 27 {
		codec := CodecMuLaw
		if enc == 27 {
			codec = CodecALaw
		}
		return openLaw(src, original, ContainerAU, PCMFormat{SampleRate: int(u(h[12:])), Channels: int(u(h[16:])), BitsPerSample: 8}, size, codec)
	}
	return pcmPayload(src, original, ContainerAU, PCMFormat{SampleRate: int(u(h[12:])), Channels: int(u(h[16:])), BitsPerSample: 8 * int(enc-1)}, false, size)
}

func openCAF(src, original io.Reader) (Decoder, error) {
	var h [48]byte
	if e := readHeader(src, h[:]); e != nil {
		return nil, e
	}
	be := binary.BigEndian
	if be.Uint32(h[:]) != 0x10000 || string(h[4:8]) != "desc" || be.Uint64(h[8:]) != 32 {
		return nil, errPCMHeader
	}
	rate := math.Float64frombits(be.Uint64(h[16:]))
	flags, channels, depth := be.Uint32(h[28:]), be.Uint32(h[40:]), be.Uint32(h[44:])
	if !(rate >= 1 && rate <= math.MaxInt32 && rate == math.Trunc(rate)) || channels == 0 || channels > 65535 {
		return nil, errPCMHeader
	}
	if string(h[24:28]) != "lpcm" || flags&^2 != 0 || depth == 0 || depth > 32 || depth%8 != 0 || be.Uint32(h[36:]) != 1 || be.Uint32(h[32:]) != channels*depth/8 {
		return nil, errPCMEncoding
	}
	for {
		if e := readHeader(src, h[:12]); e != nil {
			return nil, e
		}
		n := int64(be.Uint64(h[4:]))
		if string(h[:4]) == "data" {
			if n != -1 && n < 4 {
				return nil, errPCMHeader
			}
			if e := readHeader(src, h[:4]); e != nil {
				return nil, e
			}
			if be.Uint32(h[:]) != 0 {
				return nil, errPCMEncoding
			}
			if n != -1 {
				n -= 4 // edit count
			}
			return pcmPayload(src, original, ContainerCAF, PCMFormat{SampleRate: int(rate), Channels: int(channels), BitsPerSample: int(depth)}, flags == 2, n)
		}
		if n < 0 {
			return nil, errPCMHeader
		}
		if e := skipPCM(src, n); e != nil {
			return nil, e
		}
	}
}

func openWave64(src, original io.Reader) (Decoder, error) {
	const tail = "\xf3\xac\xd3\x11\x8c\xd1\x00\xc0\x4f\x8e\xdb\x8a"
	var h [40]byte
	if e := readHeader(src, h[:36]); e != nil {
		return nil, e
	}
	le := binary.LittleEndian
	size := int64(le.Uint64(h[12:]))
	if size < 40 || string(h[:12]) != "\x2e\x91\xcf\x11\xa5\xd6\x28\xdb\x04\xc1\x00\x00" || string(h[20:36]) != "wave"+tail {
		return nil, errPCMHeader
	}
	var f PCMFormat
	for left := size - 40; left >= 24; {
		if e := readHeader(src, h[:24]); e != nil {
			return nil, e
		}
		n := int64(le.Uint64(h[16:]))
		if n < 24 || n > left {
			return nil, errPCMHeader
		}
		if string(h[:16]) == "data"+tail {
			return pcmPayload(src, original, ContainerWave64, f, true, n-24)
		}
		pad := (8 - n%8) % 8
		if pad > left-n {
			return nil, errPCMHeader
		}
		left -= n + pad
		skip := n - 24 + pad
		if string(h[:16]) == "fmt "+tail {
			if n < 40 || f.Channels != 0 {
				return nil, errPCMHeader
			}
			var fields [16]byte
			if e := readHeader(src, fields[:]); e != nil {
				return nil, e
			}
			skip -= 16
			if le.Uint16(fields[:]) == 0xfffe {
				if n < 64 {
					return nil, errPCMHeader
				}
				if e := readHeader(src, h[:24]); e != nil {
					return nil, e
				}
				if e := validateExtension(fields, h[:24], n-24); e != nil {
					return nil, e
				}
				copy(fields[:2], h[8:10])
				skip -= 24
			}
			if le.Uint16(fields[:]) != 1 {
				return nil, errPCMEncoding
			}
			var e error
			f, e = parsePCM(fields)
			if e != nil {
				return nil, e
			}
		}
		if e := skipPCM(src, skip); e != nil {
			return nil, e
		}
	}
	return nil, errPCMHeader
}
