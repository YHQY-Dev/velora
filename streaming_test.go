package velora_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"testing/iotest"

	"github.com/YHQY-Dev/velora/v2"
)

// The wrapper deliberately hides ReaderAt, Seeker and WriterTo.
type fragmented struct {
	src  *bytes.Reader
	step int
}

func (r *fragmented) Read(p []byte) (int, error) {
	sizes := [...]int{1, 3, 2, 997, 7, 4093, 31}
	limit := sizes[r.step%len(sizes)]
	r.step++
	if len(p) > limit {
		p = p[:limit]
	}
	n, e := r.src.Read(p)
	if r.src.Len() == 0 {
		e = io.EOF
	}
	return n, e
}
func compareStream(src io.Reader, want []byte) error {
	d, err := velora.Open(src)
	if err != nil {
		return err
	}
	if _, ok := d.(velora.SeekableDecoder); ok {
		return errors.New("pipe exposed seek")
	}
	var buf [4096]byte
	offset := 0
	for round := 0; ; round++ {
		sizes := [...]int{1, 7, 513, 4095, 2, 17}
		p := buf[:sizes[round%len(sizes)]]
		n, e := d.Read(p)
		if n < 0 || n > len(p) || n > len(want)-offset || !bytes.Equal(p[:n], want[offset:offset+n]) {
			return fmt.Errorf("bad read at byte %d (n=%d)", offset, n)
		}
		offset += n
		if e == io.EOF && offset == len(want) {
			return nil
		}
		if e != nil {
			return fmt.Errorf("byte %d of %d: %w", offset, len(want), e)
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
}
func exerciseStream(t *testing.T, data []byte) {
	t.Helper()
	d, e := velora.Open(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	want, e := io.ReadAll(d)
	if e != nil || len(want) == 0 {
		t.Fatal("reference", e)
	}
	if e := compareStream(iotest.OneByteReader(bytes.NewReader(data)), want); e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	errs := make(chan error, 16)
	for i := 0; i < cap(errs); i++ {
		go func(i int) { <-start; errs <- compareStream(&fragmented{bytes.NewReader(data), i}, want) }(i)
	}
	close(start)
	for i := 0; i < cap(errs); i++ {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	// A cut on a packet boundary can be a valid shorter file. It must
	// never produce more than the full stream plus one untrimmed frame.
	for _, n := range []int{0, 1, 3, 4, 7, 15, len(data) / 2, len(data) - 1} {
		if n >= len(data) {
			continue
		}
		d, e := velora.Open(&fragmented{src: bytes.NewReader(data[:n])})
		if e != nil {
			continue
		}
		limit := int64(len(want) + 65536)
		if got, _ := io.CopyN(io.Discard, d, limit); got >= limit {
			t.Fatal("excess output after cut", n)
		}
	}
}
func TestFragmented(t *testing.T) {
	for name, data := range map[string][]byte{"wave": waveFile(2, 16, make([]byte, 8192)), "flac": constant(), "mp3": impulse(0)} {
		t.Run(name, func(t *testing.T) { exerciseStream(t, data) })
	}
}
func TestFragmentedFFmpeg(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG to generate all codecs")
	}
	for _, tc := range []struct{ name, codec, format string }{{"wave", "pcm_s24le", "wav"}, {"flac", "flac", "flac"}, {"mp3", "libmp3lame", "mp3"}, {"vorbis", "libvorbis", "ogg"}, {"opus", "libopus", "ogg"}, {"aac", "aac", "adts"}} {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir() + "/audio." + tc.format
			cmd := exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.4*sin(t*t*1100)|0.2*sin(3420*t):s=48000:d=2.3", "-c:a", tc.codec, "-f", tc.format, path)
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(out))
			}
			data, e := os.ReadFile(path)
			if e != nil {
				t.Fatal(e)
			}
			exerciseStream(t, data)
		})
	}
}
