package decode

import (
	"errors"
	"github.com/YHQY-Dev/velora/v2/internal/fault"
	"github.com/YHQY-Dev/velora/v2/stream"
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/flac"
	"github.com/YHQY-Dev/velora/v2/internal/layer3"
)

var (
	ErrInvalidMP3      = layer3.ErrInvalid
	ErrUnsupportedMP3  = layer3.ErrUnsupported
	ErrFrameRange      = flac.ErrFrameRange
	ErrUnknownFormat   = errors.New("velora: unknown audio signature")
	ErrInvalidFLAC     = flac.ErrInvalid
	ErrUnsupportedFLAC = flac.ErrUnsupported
)

type PCMFormat = stream.PCMFormat

// Decoder reads interleaved PCM. The caller retains ownership of the source.
type Decoder interface {
	io.Reader
	Format() PCMFormat
	Info() StreamInfo
}

// SeekableDecoder can reposition to an absolute zero-based PCM sample frame.
// A sample frame contains one sample per channel. Seeking to the end is valid.
type SeekableDecoder interface {
	Decoder
	SeekFrame(frame int64) error
}

type positioned struct {
	Decoder
	seek func(int64) error
}

func (d *positioned) SeekFrame(frame int64) error { return d.seek(frame) }

// Preserve seek capability across signature replay. Query the position only
// after the container header, before any buffered reads of audio data.
func seekOrigin(src io.Reader) (io.ReadSeeker, int64) {
	s, ok := src.(io.ReadSeeker)
	if !ok {
		return nil, 0
	}
	pos, err := s.Seek(0, io.SeekCurrent)
	if err != nil || pos < 0 {
		return nil, 0
	}
	return s, pos
}

// Unlike io.MultiReader, retain the underlying stream after EOF: an
// indexed decoder can resume at an earlier packet after the caller seeks.
type signatureReader struct {
	prefix []byte
	tail   io.Reader
}

func (r *signatureReader) Read(p []byte) (int, error) {
	if len(r.prefix) == 0 {
		return r.tail.Read(p)
	}
	n := copy(p, r.prefix)
	r.prefix = r.prefix[n:]
	return n, nil
}

// Open detects FLAC, RIFF/WAVE, MP3, ADTS or Ogg. M4A requires random access.
func detect(src io.Reader, o options) (Decoder, error) {
	original := src
	if o.policy == SeekDisabled {
		original = nil
	}
	input := &struct {
		signatureReader
		tag [4]byte
	}{}
	magic := input.tag[:]
	if err := readHeader(src, magic); err != nil {
		return nil, err
	}
	input.prefix, input.tail = magic, src
	if o.track > 1 && string(magic) != "\x1a\x45\xdf\xa3" && !(magic[0] == 0 && magic[1] == 0) {
		return nil, fault.TrackRange
	}
	if magic[0] == 0x0b && magic[1] == 0x77 {
		return openDolby(input, original, o)
	}
	switch string(magic[:]) {
	case "\x30\x26\xb2\x75", "DSD ", "FRM8", "\x1a\x45\xdf\xa3":
		file, ok := src.(io.ReaderAt)
		s, pos := seekOrigin(src)
		if !ok || s == nil || pos < 4 {
			return nil, fault.RandomAccess
		}
		end, e := s.Seek(0, io.SeekEnd)
		if e != nil {
			return nil, e
		}
		size := end - pos + 4
		section := io.NewSectionReader(file, pos-4, size)
		if magic[0] == 0x30 {
			return openASF(section, size, o)
		}
		if magic[0] != 0x1a {
			return OpenDSD(section, size)
		}
		return openWebM(section, size, o.track-1)
	case "tBaK":
		return openTAK(input, original, 4)
	case "MPCK":
		return openMusepack(input, original, 4)
	case "TTA1":
		return openTTA(input, original)
	case "MAC ":
		return openAPE(input, original, 4)
	case "wvpk":
		return openWavPack(input, original, 4, o)
	case "OggS":
		s, pos := seekOrigin(original)
		return openOgg(input, s, pos-4)
	case ".snd":
		return openAU(src, original)
	case "caff":
		return openCAF(src, original)
	case "riff":
		return openWave64(src, original)
	case "FORM":
		return openAIFF(input, original)
	case "RIFF", "RF64":
		return openWAVE(input, original)
	case "fLaC":
		return openFLAC(input, original)
	default:
		if magic[0] == 255 && magic[1]&0xf6 == 0xf0 {
			s, pos := seekOrigin(original)
			return openADTS(input, s, pos-4)
		}
		if magic[0] == 0 && magic[1] == 0 {
			var tag [4]byte
			if err := readHeader(src, tag[:]); err != nil {
				return nil, err
			}
			if string(tag[:]) != "ftyp" {
				return nil, ErrUnknownFormat
			}
			file, ok := src.(io.ReaderAt)
			s, pos := seekOrigin(src)
			if !ok || s == nil || pos < 8 {
				return nil, fault.RandomAccess
			}
			end, err := s.Seek(0, io.SeekEnd)
			if err != nil {
				return nil, err
			}
			size := end - pos + 8
			idx := o.track - 1
			if idx < 0 {
				idx = 0
			}
			return OpenM4ATrack(io.NewSectionReader(file, pos-8, size), size, idx)
		}
		if string(magic[:3]) == "ID3" || magic[0] == 255 && magic[1]&0xe6 == 0xe2 {
			return openMP3(input, original)
		}
		return nil, ErrUnknownFormat
	}
}

func readHeader(src io.Reader, p []byte) error {
	_, err := io.ReadFull(src, p)
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// MP3Metadata contains fields from the first Xing, Info or VBRI tag.
type MP3Metadata = layer3.Metadata

// MP3Decoder reports encoder metadata in addition to the PCM format.
type MP3Decoder interface {
	Decoder
	Metadata() MP3Metadata
}
type mp3Stream struct{ r *layer3.Reader }

func (d mp3Stream) Read(p []byte) (int, error) { return d.r.Read(p) }
func (d mp3Stream) Format() PCMFormat {
	return PCMFormat{SampleRate: d.r.Rate, Channels: d.r.Channels, BitsPerSample: 16}
}
func (d mp3Stream) Metadata() MP3Metadata { return d.r.Info }

type seekMP3 struct{ mp3Stream }

func (d *seekMP3) SeekFrame(n int64) error {
	return seekLayer3(d.r, n)
}
func seekLayer3(r *layer3.Reader, n int64) error {
	err := r.SeekFrame(n)
	if err == layer3.ErrRange {
		return ErrFrameRange
	}
	return err
}

// OpenMP3 decodes Layer III to signed 16-bit PCM. Valid gapless tags
// trim encoder delay and padding before exposing sample positions.
func OpenMP3(src io.Reader) (MP3Decoder, error) { return openMP3(src, src) }
func openMP3(src, original io.Reader) (MP3Decoder, error) {
	r, err := layer3.Open(src)
	if err != nil {
		return nil, err
	}
	d := mp3Stream{r}
	if s, pos := seekOrigin(original); s != nil {
		r.EnableSeek(s, pos)
		return &seekMP3{d}, nil
	}
	return d, nil
}

// Expose SeekFrame only when the underlying reader supports it.
type flacStream struct{ r *flac.Reader }

func (s flacStream) Read(p []byte) (int, error) { return s.r.Read(p) }
func (s flacStream) Format() PCMFormat {
	return PCMFormat{SampleRate: s.r.Rate, Channels: s.r.Channels, BitsPerSample: s.r.Bytes() * 8}
}

// OpenFLAC opens a native, fixed-format FLAC stream. Each frame is checked
// before any of its samples are returned.
func OpenFLAC(src io.Reader) (Decoder, error) {
	return openFLAC(src, src)
}

func openFLAC(src, original io.Reader) (Decoder, error) {
	r, err := flac.Open(src)
	if err != nil {
		return nil, err
	}
	d := flacStream{r}
	if s, pos := seekOrigin(original); s != nil {
		r.EnableSeek(s, pos)
		return &positioned{Decoder: d, seek: r.SeekFrame}, nil
	}
	return d, nil
}
