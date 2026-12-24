package tests

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/YHQY-Dev/velora/v2/metadata"
	"github.com/YHQY-Dev/velora/v2/packets"
)

func TestSpeexPackets(t *testing.T) {
	if !bytes.Contains(matrixFF(t, "-encoders"), []byte("libspeex")) {
		t.Skip("FFmpeg lacks libspeex")
	}
	for mode, rate := range []int{8000, 16000, 32000} {
		for _, ch := range []int{1, 2} {
			t.Run(strconv.Itoa(rate)+"/"+strconv.Itoa(ch), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "speech.spx")
				matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=732:d=1.6:r="+strconv.Itoa(rate), "-ac", strconv.Itoa(ch), "-metadata", "title=voice", "-c:a", "libspeex", path)
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				tags, err := metadata.Read(bytes.NewReader(raw))
				if err != nil || tags.Title != "voice" {
					t.Fatal(tags.Title, err)
				}
				s, err := packets.OpenSpeex(&fragmented{src: bytes.NewReader(raw)})
				if err != nil {
					t.Fatal(err)
				}
				if s.Mode != mode || s.SampleRate != rate || s.Channels != ch || s.FrameSize != rate/50 || s.FramesPerPacket != 1 {
					t.Fatal(s)
				}
				var compressed []byte
				var eos bool
				for {
					p, e := s.Next()
					if e == io.EOF {
						break
					}
					if e != nil || eos {
						t.Fatal(e)
					}
					compressed = append(compressed, p.Data...)
					eos = p.EOS
					if eos && p.Granule <= 0 {
						t.Fatal(p.Granule)
					}
				}
				want := matrixFF(t, "-i", path, "-map", "0:a", "-c", "copy", "-f", "data", "-")
				if !eos || len(want) == 0 || !bytes.Equal(want, compressed) {
					t.Fatal(eos, len(want), len(compressed))
				}
			})
		}
	}
}
