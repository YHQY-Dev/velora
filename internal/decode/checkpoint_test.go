package decode

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestHeaderCursorSurvivesThinning(t *testing.T) {
	var index seekIndex
	index.add(0, nil, func() {})
	for n := int64(1); n <= 50000; n++ {
		if index.due(n, PCMFormat{SampleRate: 1, Channels: 1, BitsPerSample: 16}) {
			index.add(n, nil, func() {})
		}
	}
	if index.before(0) == nil || len(index.points) > 64 {
		t.Fatal("lost header cursor or exceeded index bound")
	}
}

func TestIndexThinning(t *testing.T) {
	var index seekIndex
	format := PCMFormat{SampleRate: 1, Channels: 1, BitsPerSample: 16}
	var restored int64
	for n := int64(1); n <= 50000; n++ {
		if index.due(n, format) {
			pos := n
			index.add(n, nil, func() { restored = pos })
		}
		if len(index.points) > 64 {
			t.Fatal(len(index.points))
		}
	}
	for i, p := range index.points {
		if i > 0 && index.points[i-1].position >= p.position {
			t.Fatal("unordered", i)
		}
		if index.before(p.position-1) == &index.points[i] || index.before(p.position) != &index.points[i] {
			t.Fatal(i)
		}
		p.restore()
		if restored != p.position {
			t.Fatal(i)
		}
	}
}

// Exercise partial reads, repeated restores at EOF, exact packet boundaries,
// and a seek into the initial interval followed by a jump to a later state.
func TestCheckpointFFmpeg(t *testing.T) {
	ff := os.Getenv("FFMPEG")
	if ff == "" {
		t.Skip("set FFMPEG for seek integration")
	}
	for _, tc := range []struct{ name, codec string }{{"ogg", "libvorbis"}, {"opus", "libopus"}, {"aac", "aac"}, {"m4a", "aac"}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "signal."+tc.name)
			args := []string{"-v", "error", "-f", "lavfi", "-i", "aevalsrc=0.3*sin(3000*t*t)|0.25*sin(6543*t):s=48000", "-t", "7.6", "-c:a", tc.codec, path}
			if out, err := exec.Command(ff, args...).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			src := bytes.NewReader(append([]byte("skip"), data...))
			src.Seek(4, io.SeekStart)
			decoder, err := Open(src)
			if err != nil {
				t.Fatal(err)
			}
			want, err := io.ReadAll(decoder)
			if err != nil {
				t.Fatal(err)
			}
			var index *seekIndex
			switch d := decoder.(type) {
			case *seekAAC:
				index = &d.index
			case *seekOgg:
				index = &d.index
				original := d.link
				if err := d.SeekFrame(0); err != nil || d.link != original {
					t.Fatal("rewind did not reuse Ogg setup", err)
				}
			default:
				t.Fatal("not indexed")
			}
			if len(index.points) < 2 {
				t.Fatal("too few checkpoints", len(index.points))
			}
			end := int64(len(want) / 4)
			p := index.points[1].position / 4
			for _, target := range []int64{p, p + 1, p - 1, end - 1, 0, end - 9999, 123, p + 5000, end, p} {
				if e := decoder.(SeekableDecoder).SeekFrame(target); e != nil {
					t.Fatal(target, e)
				}
				got, err := io.ReadAll(io.LimitReader(decoder, 134267))
				if err != nil {
					t.Fatal(err)
				}
				ref := want[target*4:]
				if len(ref) > 134267 {
					ref = ref[:134267]
				}
				if !bytes.Equal(got, ref) {
					t.Fatal("seek mismatch", target, len(got), len(ref))
				}
			}
			if err := decoder.(SeekableDecoder).SeekFrame(end + 1); err != ErrFrameRange {
				t.Fatal(err)
			}
		})
	}
}
