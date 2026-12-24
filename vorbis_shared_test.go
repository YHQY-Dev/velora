package velora_test

import (
	"bytes"
	"fmt"
	"io"
	"testing"
)

func TestVorbisSharedSetup(t *testing.T) {
	type fixture struct{ data, pcm []byte }
	var cases []fixture
	for _, quality := range []string{"2", "5"} {
		data := matrixFF(t, "-f", "lavfi", "-i", "anoisesrc=seed=52:d=0.3:r=48000", "-ac", "2", "-c:a", "libvorbis", "-q:a", quality, "-f", "ogg", "-")
		pcm, e := io.ReadAll(matrixOpen(t, data))
		if e != nil || len(pcm) == 0 {
			t.Fatal(e)
		}
		cases = append(cases, fixture{data, pcm})
	}
	for i := 0; i < 12; i++ {
		tc := cases[i%2]
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for j := 0; j < 4; j++ {
				p, e := io.ReadAll(matrixOpen(t, tc.data))
				if e != nil || !bytes.Equal(p, tc.pcm) {
					t.Fatal(j, e)
				}
			}
		})
	}
}
