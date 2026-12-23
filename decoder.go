package velora

import (
	"bytes"
	"errors"
	"io"

	"github.com/YHQY-Dev/velora/internal/flac"
	"github.com/YHQY-Dev/velora/internal/layer3"
)

var (
	ErrInvalidMP3      = layer3.ErrInvalid
	ErrUnsupportedMP3  = layer3.ErrUnsupported
	ErrFrameRange      = flac.ErrFrameRange
	ErrUnknownFormat   = errors.New("velora: unknown audio signature")
	ErrInvalidFLAC     = flac.ErrInvalid
	ErrUnsupportedFLAC = flac.ErrUnsupported
)

// PCMFormat describes interleaved samples. Eight-bit PCM is unsigned;
// wider samples are signed little-endian integers.
type PCMFormat struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
}

// Decoder reads interleaved PCM. The caller retains ownership of the source.
type Decoder interface {
	io.Reader
	Format() PCMFormat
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

// Open detects native FLAC, RIFF/WAVE or MP3 without requiring a seekable source.
func Open(src io.Reader) (Decoder, error) {
	var magic [4]byte
	if err := readHeader(src, magic[:]); err != nil {
		return nil, err
	}
	input := io.MultiReader(bytes.NewReader(magic[:]), src)
	switch string(magic[:]) {
	case "RIFF":
		return openWAVE(input, src)
	case "fLaC":
		return openFLAC(input, src)
	default:
		if string(magic[:3]) == "ID3" || magic[0] == 255 && magic[1]&0xe6 == 0xe2 {
			return OpenMP3(input)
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

// OpenMP3 decodes MPEG-1 Layer III to signed 16-bit PCM, without gapless trimming.
func OpenMP3(src io.Reader) (Decoder, error) {
	r, err := layer3.Open(src)
	if err != nil {
		return nil, err
	}
	return pcmStream{r, PCMFormat{SampleRate: r.Rate, Channels: r.Channels, BitsPerSample: 16}}, nil
}

type pcmStream struct {
	io.Reader
	format PCMFormat
}

func (s pcmStream) Format() PCMFormat { return s.format }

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
	d := pcmStream{r, PCMFormat{SampleRate: r.Rate, Channels: r.Channels, BitsPerSample: r.Depth}}
	if s, pos := seekOrigin(original); s != nil {
		r.EnableSeek(s, pos)
		return &positioned{Decoder: d, seek: r.SeekFrame}, nil
	}
	return d, nil
}
