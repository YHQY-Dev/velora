package tests

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YHQY-Dev/velora/v2"
)

// TestLocalLibrary is opt-in. No media or file names are uploaded. Test
// numbers follow lexical walk order; a failure names the local input.
func TestLocalLibrary(t *testing.T) {
	root := os.Getenv("VELORA_LIBRARY")
	if root == "" {
		t.Skip("set VELORA_LIBRARY to a local test collection")
	}
	var files, passed, exact, floating int
	ff := os.Getenv("VELORA_LIBRARY_FFMPEG")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp3", ".wav", ".flac", ".ogg", ".opus", ".oga", ".ape", ".wv", ".m4a", ".aac", ".aiff", ".aif", ".aifc", ".tta", ".w64", ".au", ".caf", ".dsf", ".dff", ".webm", ".mpc", ".tak", ".ac3", ".eac3", ".wma", ".asf", ".mka":
		default:
			return nil
		}
		files++
		if t.Run(fmt.Sprintf("file%06d", files), func(t *testing.T) {
			f, e := os.Open(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			d, e := velora.Open(f)
			if e != nil {
				t.Fatal(path, e)
			}
			format := d.Format()
			width := int64(format.Channels * format.BitsPerSample / 8)
			var sink io.Writer = io.Discard
			digest := sha256.New()
			pcm := referencePCM(d.Info().Codec, format)
			if ff != "" && pcm != "" {
				sink = digest
			}
			n, e := io.Copy(sink, d)
			if e != nil || width <= 0 || n%width != 0 {
				t.Fatal(path, n, e, format)
			}
			if total := d.Info().TotalFrames; total >= 0 && total != n/width {
				t.Fatal(path, "length", total, n/width)
			}
			if ff != "" {
				switch {
				case pcm != "":
					compareLibraryPCM(t, ff, path, pcm, digest.Sum(nil))
					exact++
					if d.Info().Codec == velora.CodecFLAC && os.Getenv("VELORA_LIBRARY_DEEP") == "1" {
						compareFloatFile(t, ff, path, 0)
						floating++
					}
				case supportsFloatReference(d.Info()):
					compareFloatFile(t, ff, path, 40)
					floating++
				}
			}
			checkLibrarySeeks(t, path, d, n, width)
		}) {
			passed++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no recognized audio files")
	}
	t.Logf("decoded and checked %d/%d files; FFmpeg exact: %d, float: %d", passed, files, exact, floating)
	if ff != "" && exact+floating == 0 {
		t.Error("no eligible PCM comparisons passed")
	}
}

// Keep the reference cursor independent of the decoder being repositioned.
func checkLibrarySeeks(t *testing.T, path string, d velora.Decoder, n, width int64) {
	t.Helper()
	if n == 0 {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	linear, err := velora.Open(f)
	if err != nil {
		t.Fatal(path, err)
	}
	// Read non-overlapping windows in order, then visit them out of order.
	frames := n / width
	window := frames / 8
	if window > 4096/width {
		window = 4096 / width
	}
	points := []int64{0, frames / 4, frames / 2, frames / 4 * 3, frames - window}
	order := []int{4, 1, 3, 2, 0}
	if window == 0 {
		window, order = frames, []int{0}
	}
	var offset int64
	want := make([][]byte, len(order))
	for i := range order {
		start := points[i] * width
		if _, err := io.CopyN(io.Discard, linear, start-offset); err != nil {
			t.Fatal(path, err)
		}
		want[i] = make([]byte, window*width)
		if _, err := io.ReadFull(linear, want[i]); err != nil {
			t.Fatal(path, err)
		}
		offset = start + window*width
	}
	if os.Getenv("VELORA_LIBRARY_DEEP") == "1" && (d.Info().Codec == velora.CodecMP3 || d.Info().Codec == velora.CodecFLAC) {
		checkColdWindows(t, f, d.Info().Codec, points, order, want, width, d.Format())
	}
	got := make([]byte, window*width)
	for _, i := range order {
		if err := velora.SeekFrame(d, points[i]); err != nil {
			t.Fatal(path, points[i], err)
		}
		if _, err := io.ReadFull(d, got); err != nil || !bytes.Equal(got, want[i]) {
			t.Fatal(path, "seek mismatch", points[i], err)
		}
	}
}

// Start with a fresh decoder so the first seek cannot use an index
// built during the full pass. Also check float conversion after seeking.
func checkColdWindows(t *testing.T, f *os.File, codec velora.Codec, points []int64, order []int, want [][]byte, width int64, format velora.PCMFormat) {
	t.Helper()
	if _, e := f.Seek(0, io.SeekStart); e != nil {
		t.Fatal(e)
	}
	cold, e := velora.Open(f)
	if e != nil {
		t.Fatal(e)
	}
	got := make([]byte, len(want[0]))
	for _, i := range order {
		if e := velora.SeekFrame(cold, points[i]); e != nil {
			t.Fatal(e)
		}
		if _, e := io.ReadFull(cold, got); e != nil || !bytes.Equal(got, want[i]) {
			t.Fatal("cold seek", points[i], e)
		}
	}
	if codec != velora.CodecFLAC || (format.BitsPerSample != 16 && format.BitsPerSample != 24) {
		return
	}
	if _, e := f.Seek(0, io.SeekStart); e != nil {
		t.Fatal(e)
	}
	fd, e := velora.OpenFloat32(f)
	if e != nil {
		t.Fatal(e)
	}
	size := int(width) / format.Channels
	samples := make([]float32, len(got)/size)
	for _, i := range order {
		if e := velora.SeekFrame(fd, points[i]); e != nil {
			t.Fatal(e)
		}
		for at := 0; at < len(samples); {
			n, e := fd.Read(samples[at:])
			at += n
			if n == 0 || e != nil && (e != io.EOF || at < len(samples)) {
				t.Fatal(points[i], at, e)
			}
		}
		for j, x := range samples {
			p := want[i][j*size:]
			value := int32(int16(binary.LittleEndian.Uint16(p))) << 16
			if size == 3 {
				value = int32(p[0])<<8 | int32(p[1])<<16 | int32(p[2])<<24
			}
			if x != float32(value)/2147483648 {
				t.Fatal("float seek", points[i], j)
			}
		}
	}
}

func referencePCM(codec velora.Codec, format velora.PCMFormat) string {
	switch codec {
	case velora.CodecPCM, velora.CodecFLAC, velora.CodecALAC, velora.CodecAPE, velora.CodecTTA, velora.CodecTAK, velora.CodecWavPack:
	default:
		return ""
	}
	if format.Channels > 2 || (format.BitsPerSample != 16 && format.BitsPerSample != 24) {
		return ""
	}
	return fmt.Sprintf("s%dle", format.BitsPerSample)
}

// Compare the whole stream without keeping either decoded copy in memory.
func compareLibraryPCM(t *testing.T, ff, path, pcm string, got []byte) {
	t.Helper()
	cmd := exec.Command(ff, "-nostdin", "-v", "error", "-xerror", "-i", path, "-map", "0:a:0", "-f", pcm, "-")
	want := sha256.New()
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = want, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(path, err, stderr.String())
	}
	if !bytes.Equal(got, want.Sum(nil)) {
		t.Fatal(path, "FFmpeg PCM mismatch", pcm)
	}
}
