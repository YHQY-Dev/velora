# MP3 decoding benchmarks

See [P10 measurements](../../docs/reference/performance.md) for the current amd64 S16 decoder against Velora `3aa5b4b` and the optimized go-mp3 fork, including 11 music excerpts. The following earlier comparison includes F32 and other Go decoders.

## Historical comparison: `699dec7` vs `8b11b3d`

Windows/amd64 · Intel Core i5-14600K · Go 1.27.0 · `-cpu=1`. Median of five runs, three full decodes per run. The order of the baseline, default and purego binaries alternated. Inputs are 30-second synthetic MP3s encoded with FFmpeg 9.0.2 and libmp3lame without Xing tags. Times include decoder construction and decoding from memory, not file I/O, encoding or playback.

| Decoder / native output | Stereo 44.1 kHz CBR (ms) | B/op | allocs/op | Mono 48 kHz VBR (ms) | B/op | allocs/op |
|---|---:|---:|---:|---:|---:|---:|
| Velora `8b11b3d` S16 | 15.07 | 41136 | 4 | 9.98 | 41136 | 4 |
| Velora `8b11b3d` F32 | 15.61 | 50496 | 4 | 10.85 | 50496 | 4 |
| Velora purego S16 | 54.90 | 41024 | 3 | 32.26 | 41024 | 3 |
| Velora purego F32 | 53.08 | 49216 | 3 | 31.73 | 49216 | 3 |
| Velora AVX2 + FMA S16 | **10.12** | 41024 | 3 | **7.74** | 41024 | 3 |
| Velora AVX2 + FMA F32 | **10.01** | 49216 | 3 | **7.63** | 49216 | 3 |
| gen2brain/mp3 v0.1.2 F32 | 10.87 | 10042944 | 41419 | 12.74 | 10906368 | 45055 |
| tphakala/go-mp3 v0.5.0 F32 | 14.05 | 0 | 0 | 12.52 | 0 | 0 |

Velora S16 throughput improved by 1.49× on stereo and 1.29× on mono over `8b11b3d`. Velora had the lowest median F32 time on both signals. These two files do not isolate the effect of channel count: they also differ in signal, bitrate mode and sample rate. This compares native APIs, **not identical output or memory models**: Velora and gen2brain read non-seekable streams, tphakala takes an in-memory byte slice frame by frame. Velora packs S16LE with SIMD but writes F32 without quantization or clipping. The harness reuses output buffers and checks sample counts, not PCM equivalence. B/op counts cumulative heap allocation, not peak memory. Seekable input additionally allocates a sparse index. No ARM64 timing is inferred from x86 results.

A separate external 44.1 kHz stereo song (9,584,893 input bytes; 21,128,792 samples after trimming) took **152.59 ms S16 / 153.70 ms F32**, versus 196.30 / 207.17 ms at `8b11b3d`. Five alternating runs, one decode each, four allocations per decode including metadata. The file has an Info tag, so this comparison uses only the two Velora builds and is not a peer ranking.

## Reproduce

Run in this separate Go module. Peer dependencies are not linked into Velora. Use a temporary directory outside the repository.

```sh
tmp=$(mktemp -d)
ffmpeg -v error -f lavfi -i 'aevalsrc=0.2*sin(t*3240)+0.1*sin(t*t*310)|0.4*sin(t*2115)' -t 30 -c:a libmp3lame -b:a 192k -write_xing 0 "$tmp/stereo.mp3"
ffmpeg -v error -f lavfi -i 'anoisesrc=seed=223:amplitude=0.3' -ar 48000 -t 30 -c:a libmp3lame -q:a 3 -write_xing 0 "$tmp/mono.mp3"
for input in "$tmp"/*.mp3; do
  MP3_FILE="$input" go test -run '^$' -bench Decode -cpu=1 -benchmem -benchtime=3x -count=5
  MP3_FILE="$input" go test -tags purego -run '^$' -bench Decode/Velora -cpu=1 -benchmem -benchtime=3x -count=5
done
```

For the baseline, check out `8b11b3d` separately and use its own `benchmarks/mp3` module with `-bench Decode/Velora`. For a tagged file, restrict both builds to Velora. For profiling, use `-bench Decode/Velora -benchtime=2s -cpuprofile=cpu.out` and `go tool pprof -top cpu.out`. On stereo the original `filter.render` accounted for 93.42% cumulative CPU time, motivating the transform and synthesis changes.

## Regression checks

Run `bash compare.sh /path/to/base /tmp/velora-results` from this directory with FFmpeg on PATH. The script compiles the same `stream_test.go` against each checkout, warms up both builds, then alternates five pairs of single-CPU runs (400 ms per case). This is a separate measurement from the three-iteration peer comparison above. A changed output length, a slowdown over 12% in at least four pairs, a median increase in allocations or a median increase over 10% in B/op fails the check.

The MP3 workflow runs on native Linux amd64 and arm64 runners, comparing against the PR base, previous main commit or a manually specified revision. Download the per-run artifacts for raw timings. The workflow also runs scalar tests, frame fuzzing and the FFmpeg matrix. [Previous native run](https://github.com/YHQY-Dev/velora/actions/runs/51228747025) (`3f77e9b` → `8b11b3d`): ARM64 stereo 56.79 → 44.93 ms, mono 36.70 → 27.11 ms. These numbers predate the current NEON changes.

## PCM and seeking

`FFMPEG=ffmpeg go test -run TestFFmpeg -count=1` generates temporary inputs. The matrix covers nine rates, four signals (sine, seeded noise, different and identical stereo channels), CBR 64 kbit/s and VBR quality 3. All 72 streams matched the length of FFmpeg `mp3float` converted to S16LE, with a maximum absolute difference of one quantization step. The test also checks F32 sample counts and values against Velora S16 after clipping, with 0.502 units of tolerance for integer rounding and float32 precision. Seeks are compared against sequential Velora output in each format. One additional local song (21,128,792 interleaved samples) met the same PCM bound; no music is distributed here.

This is not a universal error bound. In a separate hand-built MPEG-2 intensity-stereo probe, position 7 in a three-bit partition differed from FFmpeg 9.0.2 by up to 261 S16 units (77 with M/S). Velora treats the all-ones position as reserved under ISO/IEC 13818-3, falling back to independent channels or M/S. See `TestIntensityReservedPosition`. The ordinary encoder matrix does not exercise every intensity-stereo mode.
