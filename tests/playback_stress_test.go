package tests

import (
	"bytes"
	"fmt"
	"io"
	"math/rand"
	"runtime"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// A shared immutable compressed input, but independent decoder cursors and
// output. Mix small forward drags, reverse drags and cold jumps. The odd
// read length deliberately leaves a partial sample before each seek.
func TestPlaybackStress(t *testing.T) {
	for _, tc := range []struct{ codec, format string }{{"libmp3lame", "mp3"}, {"flac", "flac"}, {"aac", "adts"}, {"libopus", "ogg"}, {"libvorbis", "ogg"}} {
		t.Run(tc.codec, func(t *testing.T) {
			raw := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=691:r=48000:d=10", "-ac", "2", "-c:a", tc.codec, "-f", tc.format, "-")
			first := matrixOpen(t, raw)
			stride := first.Format().Channels * first.Format().BitsPerSample / 8
			want, err := io.ReadAll(first)
			if err != nil || len(want) < 9*48000*stride {
				t.Fatal(len(want), err)
			}
			for worker := 0; worker < 4; worker++ {
				worker := worker
				t.Run(fmt.Sprint(worker), func(t *testing.T) {
					t.Parallel()
					rng := rand.New(rand.NewSource(int64(301 + worker)))
					d := matrixOpen(t, raw)
					var buf [1573]byte
					limit := (len(want) - len(buf)) / stride
					pos := 0
					for i := 0; i < 192; i++ {
						switch i % 16 {
						case 0, 1, 2, 3:
							pos = rng.Intn(limit)
						case 4, 5, 6, 7:
							pos = (pos + limit - 733) % limit
						default:
							pos = (pos + 811) % limit
						}
						if err := v.SeekFrame(d, int64(pos)); err != nil {
							t.Fatal(i, pos, err)
						}
						if _, err := io.ReadFull(d, buf[:]); err != nil || !bytes.Equal(buf[:], want[pos*stride:pos*stride+len(buf)]) {
							t.Fatal("scrub", i, pos, err)
						}
						for j := range buf {
							buf[j] = 0xff
						}
					}
					// Periodic empty reads, small chunks, and EOF with final data.
					src := &jitterPipe{src: bytes.NewReader(raw), rng: rng}
					pipe, err := v.Open(src)
					if err != nil {
						t.Fatal(err)
					}
					for at := 0; at < len(want); {
						n, err := pipe.Read(buf[:])
						if n == 0 || at+n > len(want) || !bytes.Equal(buf[:n], want[at:at+n]) {
							t.Fatal("pipe", at, n, err)
						}
						at += n
						if err != nil && !(err == io.EOF && at == len(want)) {
							t.Fatal(at, err)
						}
					}
					if n, e := pipe.Read(buf[:]); n != 0 || e != io.EOF {
						t.Fatal(n, e)
					}
				})
			}
		})
	}
}

type jitterPipe struct {
	src   *bytes.Reader
	rng   *rand.Rand
	calls int
}

func (s *jitterPipe) Read(p []byte) (int, error) {
	s.calls++
	if s.calls%29 == 0 {
		runtime.Gosched()
		return 0, nil
	}
	if k := 1 + s.rng.Intn(317); k < len(p) {
		p = p[:k]
	}
	n, err := s.src.Read(p)
	if n > 0 && s.src.Len() == 0 {
		return n, io.EOF
	}
	return n, err
}
