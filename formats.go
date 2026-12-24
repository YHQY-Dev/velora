package velora

import "github.com/YHQY-Dev/velora/v2/internal/decode"
import "io"
import "github.com/YHQY-Dev/velora/v2/stream"

// PCMFormat describes the bytes returned by Decoder.Read.
type PCMFormat = stream.PCMFormat
type Codec = stream.Codec
type Container = stream.Container

// StreamInfo reports the playable timeline and ordered output layout.
type StreamInfo = stream.Info

// ChannelLayout is a WAVE speaker mask in ascending bit order; zero is unknown.
type ChannelLayout = stream.ChannelLayout

// MP3Metadata describes Xing, Info or VBRI fields, not instructions to trim PCM.
type MP3Metadata = decode.MP3Metadata
type MP3Decoder interface {
	Decoder
	Metadata() MP3Metadata
}
type FloatMP3 interface {
	FloatDecoder
	Metadata() MP3Metadata
}

const (
	CodecAC3          = decode.CodecAC3
	CodecEAC3         = decode.CodecEAC3
	CodecWMA          = decode.CodecWMA
	ContainerAC3      = decode.ContainerAC3
	ContainerEAC3     = decode.ContainerEAC3
	ContainerASF      = decode.ContainerASF
	ContainerMatroska = decode.ContainerMatroska
	CodecAAC          = decode.CodecAAC
	CodecALAC         = decode.CodecALAC
	CodecAPE          = decode.CodecAPE
	CodecDSD          = decode.CodecDSD
	CodecFLAC         = decode.CodecFLAC
	CodecMP3          = decode.CodecMP3
	CodecMusepack     = decode.CodecMusepack
	CodecOpus         = decode.CodecOpus
	CodecPCM          = decode.CodecPCM
	CodecALaw         = decode.CodecALaw
	CodecMuLaw        = decode.CodecMuLaw
	CodecIMA          = decode.CodecIMA
	CodecMSADPCM      = decode.CodecMSADPCM
	CodecTAK          = decode.CodecTAK
	CodecTTA          = decode.CodecTTA
	CodecVorbis       = decode.CodecVorbis
	CodecWavPack      = decode.CodecWavPack
	ContainerADTS     = decode.ContainerADTS
	ContainerAIFC     = decode.ContainerAIFC
	ContainerAIFF     = decode.ContainerAIFF
	ContainerAPE      = decode.ContainerAPE
	ContainerAU       = decode.ContainerAU
	ContainerCAF      = decode.ContainerCAF
	ContainerDFF      = decode.ContainerDFF
	ContainerDSF      = decode.ContainerDSF
	ContainerFLAC     = decode.ContainerFLAC
	ContainerM4A      = decode.ContainerM4A
	ContainerMP3      = decode.ContainerMP3
	ContainerMusepack = decode.ContainerMusepack
	ContainerOgg      = decode.ContainerOgg
	ContainerTAK      = decode.ContainerTAK
	ContainerTTA      = decode.ContainerTTA
	ContainerWAVE     = decode.ContainerWAVE
	ContainerWavPack  = decode.ContainerWavPack
	ContainerWave64   = decode.ContainerWave64
	ContainerWebM     = decode.ContainerWebM
)

func OpenADTS(src io.Reader) (Decoder, error)                { return decode.OpenADTS(src) }
func OpenM4A(src io.ReaderAt, size int64) (Decoder, error)   { return decode.OpenM4A(src, size) }
func M4ATrackCount(src io.ReaderAt, size int64) (int, error) { return decode.M4ATrackCount(src, size) }
func OpenM4ATrack(src io.ReaderAt, size int64, index int) (Decoder, error) {
	return decode.OpenM4ATrack(src, size, index)
}
func OpenAIFF(src io.Reader) (Decoder, error)              { return decode.OpenAIFF(src) }
func OpenAPE(src io.Reader) (Decoder, error)               { return decode.OpenAPE(src) }
func OpenMP3(src io.Reader) (MP3Decoder, error)            { return decode.OpenMP3(src) }
func OpenFLAC(src io.Reader) (Decoder, error)              { return decode.OpenFLAC(src) }
func OpenDSD(src io.ReaderAt, size int64) (Decoder, error) { return decode.OpenDSD(src, size) }
func OpenMP3Float32(src io.Reader) (FloatMP3, error)       { return decode.OpenMP3Float32(src) }
func OpenMusepack(src io.Reader) (Decoder, error)          { return decode.OpenMusepack(src) }
func OpenOgg(src io.Reader) (Decoder, error)               { return decode.OpenOgg(src) }
func OpenTAK(src io.Reader) (Decoder, error)               { return decode.OpenTAK(src) }
func OpenWAVE(src io.Reader) (Decoder, error)              { return decode.OpenWAVE(src) }
func OpenWavPackCorrectedFloat32(src, correction io.ReadSeeker) (FloatDecoder, error) {
	return decode.OpenWavPackCorrectedFloat32(src, correction)
}
func OpenWavPackCorrected(src, correction io.ReadSeeker) (Decoder, error) {
	return decode.OpenWavPackCorrected(src, correction)
}
func OpenWavPack(src io.Reader) (Decoder, error)            { return decode.OpenWavPack(src) }
func OpenWebM(src io.ReaderAt, size int64) (Decoder, error) { return decode.OpenWebM(src, size) }
