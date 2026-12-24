package velora

import "github.com/YHQY-Dev/velora/v2/internal/decode"
import "github.com/YHQY-Dev/velora/v2/internal/fault"

// Match with errors.Is. Unrecognized input errors retain their original identity.
var (
	ErrLimit             = fault.Limit
	ErrTrackRange        = fault.TrackRange
	ErrRandomAccess      = fault.RandomAccess
	ErrCorrupt           = decode.ErrCorrupt
	ErrFrameRange        = decode.ErrFrameRange
	ErrInvalidAAC        = decode.ErrInvalidAAC
	ErrInvalidAIFF       = decode.ErrInvalidAIFF
	ErrInvalidFLAC       = decode.ErrInvalidFLAC
	ErrInvalidMP3        = decode.ErrInvalidMP3
	ErrInvalidOgg        = decode.ErrInvalidOgg
	ErrInvalidOption     = decode.ErrInvalidOption
	ErrInvalidVorbis     = decode.ErrInvalidVorbis
	ErrInvalidWAVE       = decode.ErrInvalidWAVE
	ErrNotSeekable       = decode.ErrNotSeekable
	ErrTruncated         = decode.ErrTruncated
	ErrUnknownFormat     = decode.ErrUnknownFormat
	ErrUnsupported       = decode.ErrUnsupported
	ErrUnsupportedAAC    = decode.ErrUnsupportedAAC
	ErrUnsupportedAIFF   = decode.ErrUnsupportedAIFF
	ErrUnsupportedFLAC   = decode.ErrUnsupportedFLAC
	ErrUnsupportedMP3    = decode.ErrUnsupportedMP3
	ErrUnsupportedOgg    = decode.ErrUnsupportedOgg
	ErrUnsupportedVorbis = decode.ErrUnsupportedVorbis
	ErrUnsupportedWAVE   = decode.ErrUnsupportedWAVE
)
