package velora

import (
	"io"

	"github.com/YHQY-Dev/velora/v2/internal/decode"
)

// ErrOpusIndex identifies a stale, incompatible or damaged cache.
var ErrOpusIndex = decode.ErrOpusIndex

// BuildOpusIndex scans a single family-0 Ogg Opus stream once. The returned
// local cache holds synthesis history, not just offsets; protect it like the
// audio. No file is written. budget is at least 24 KiB, capped at 24 MiB.
// A resumable CELT page boundary after one second is required. Streams without
// one and chained inputs are unsupported. Use Open for general playback.
func BuildOpusIndex(src io.ReaderAt, size int64, budget int) ([]byte, error) {
	return decode.BuildOpusIndex(src, size, budget)
}

// OpenIndexedOpus verifies the complete source and a trusted local index before
// returning an exact S16 decoder. The checksum detects changes, not forgery.
// Keep src open and immutable. The index bytes are not retained and can be
// shared across concurrent opens. Rebuild caches after upgrading Velora.
func OpenIndexedOpus(src io.ReaderAt, size int64, index []byte) (SeekableDecoder, error) {
	return decode.OpenIndexedOpus(src, size, index)
}
