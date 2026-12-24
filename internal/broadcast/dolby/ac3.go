package dolby

const (
	// BlockLength is the samples per channel of an audio block.
	BlockLength = 256

	// FrameLength is the samples per channel of an AC-3 syncframe, its six
	// audio blocks, and so of an MP4 sample of AC-3.
	FrameLength = 6 * BlockLength

	// MaxChannels bounds the output planes of one substream.
	MaxChannels = 6
)

// Speaker lanes in the core output.
const (
	Left = iota
	Right
	Center
	LFE
	LeftSurround
	RightSurround
)
