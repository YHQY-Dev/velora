package tests

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v "github.com/YHQY-Dev/velora/v2"
)

// BenchmarkLibraryDecode uses one local file per format. Do not include
// file names in benchmark labels or retain any decoded samples on disk.
func BenchmarkLibraryDecode(b *testing.B) { benchmarkLibrary(b, false) }

// BenchmarkLibraryMemory isolates decode costs by loading only the current
// encoded input, outside the timed region. No PCM is retained.
func BenchmarkLibraryMemory(b *testing.B) { benchmarkLibrary(b, true) }

func benchmarkLibrary(b *testing.B, memory bool) {
	root := os.Getenv("VELORA_LIBRARY")
	if root == "" {
		b.Skip("set VELORA_LIBRARY")
	}
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".flac" && ext != ".mp3" {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		d, err := v.Open(f)
		if err != nil {
			return err
		}
		name := "MP3"
		if d.Info().Codec == v.CodecFLAC {
			switch d.Format().BitsPerSample {
			case 16:
				name = "FLAC16"
			case 24:
				name = "FLAC24"
			default:
				return nil
			}
		}
		if seen[name] {
			return nil
		}
		seen[name] = true
		b.Run(name, func(b *testing.B) {
			s := &scanCount{ReadSeeker: f}
			if memory {
				const limit = 256 << 20
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					b.Fatal(err)
				}
				data, err := io.ReadAll(io.LimitReader(f, limit+1))
				if err != nil {
					b.Fatal(err)
				}
				if len(data) > limit {
					b.Skip("encoded file exceeds 256 MiB")
				}
				s.ReadSeeker = bytes.NewReader(data)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, e := s.Seek(0, io.SeekStart); e != nil {
					b.Fatal(e)
				}
				decoder, e := v.Open(s)
				if e != nil {
					b.Fatal(e)
				}
				n, e := io.Copy(io.Discard, decoder)
				if e != nil {
					b.Fatal(e)
				}
				b.SetBytes(n)
			}
			b.ReportMetric(float64(s.calls)/float64(b.N), "reads/op")
		})
		if len(seen) == 3 {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		b.Fatal(err)
	}
}
