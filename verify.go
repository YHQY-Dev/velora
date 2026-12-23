package velora

import (
	"crypto/md5"
	"errors"
	"io"

	"github.com/YHQY-Dev/velora/internal/flac"
)

var (
	ErrNoFLACDigest       = errors.New("velora: FLAC stream has no MD5 digest")
	ErrFLACDigestMismatch = errors.New("velora: FLAC PCM does not match STREAMINFO MD5")
)

// VerifyFLAC reads the native FLAC stream through EOF and checks its
// STREAMINFO digest. MD5 is a format checksum, not proof of authenticity.
// Ordinary decoding and seeking do not pay for this optional pass.
func VerifyFLAC(src io.Reader) error {
	r, err := flac.Open(src)
	if err != nil {
		return err
	}
	if r.Digest == [16]byte{} {
		return ErrNoFLACDigest
	}
	h := md5.New()
	buf := make([]byte, 32768)
	for {
		n, err := r.Read(buf)
		// RFC 9639 hashes signed samples. The public PCM format biases 8-bit output.
		if r.Depth == 8 {
			for i := range buf[:n] {
				buf[i] ^= 128
			}
		}
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	var got [16]byte
	h.Sum(got[:0])
	if got != r.Digest {
		return ErrFLACDigestMismatch
	}
	return nil
}
