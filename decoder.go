package velora

import (
	"bytes"
	"errors"
	"io"

	"github.com/YHQY-Dev/velora/internal/flac"
)

var (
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

// Open detects native FLAC or RIFF/WAVE without requiring a seekable source.
func Open(src io.Reader) (Decoder, error) {
	var magic [4]byte
	if err := readHeader(src, magic[:]); err != nil {
		return nil, err
	}
	input := io.MultiReader(bytes.NewReader(magic[:]), src)
	switch string(magic[:]) {
	case "RIFF":
		d, err := OpenWAVE(input)
		if err != nil {
			return nil, err
		}
		return d, nil
	case "fLaC":
		return OpenFLAC(input)
	default:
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

type flacStream struct{ *flac.Reader }

func (s flacStream) Format() PCMFormat {
	return PCMFormat{SampleRate: s.Rate, Channels: s.Channels, BitsPerSample: s.Depth}
}

// OpenFLAC opens a native, fixed-format FLAC stream. Each frame is checked
// before any of its samples are returned.
func OpenFLAC(src io.Reader) (Decoder, error) {
	r, err := flac.Open(src)
	if err != nil {
		return nil, err
	}
	return flacStream{r}, nil
}
