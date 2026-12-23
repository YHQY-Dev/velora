# Audio decoder measurements

## P9: Vorbis

Windows/amd64, Go 1.27.0, Core i5-14600K. Five alternating pairs, single CPU, 400 ms per case. The baseline is the initial local P8 implementation (not `699dec7`, which predates Vorbis). The candidate uses an N/2 complex FFT instead of a zero-padded 2N transform, preallocated code trees and eight-bit prefix lookups. Both runs include setup and full S16 decoding of 30 seconds encoded with libvorbis quality 5.

| Input | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| 44.1 kHz stereo, synthesized tones | 73.66 → 34.06 ms | −53.30% | 500 → 244 |
| 48 kHz mono, seeded noise | 48.92 → 21.90 ms | −55.23% | 499 → 233 |

Run `bash benchmarks/mp3/compare.sh /path/to/vorbis-capable-base /tmp/audio/vorbis Vorbis` to compare two Vorbis-capable trees. The paired percentage is the median of ratios, not the ratio of the two medians.

## P9: shared SIMD transform and ADTS buffer reuse

A separate five-pair run on the same host compares the scalar FFT above against AVX2. AAC also reuses the transport header and packet storage. Inputs are 30 seconds, using the same signal generators as above. AAC uses the FFmpeg AAC-LC encoder at 192/96 kbit/s. The baseline is the local pre-SIMD tree, not a published version. No speedup is inferred for ARM64: 55 NEON stage configurations passed a bitwise comparison under emulation, pending native timing.

| Codec | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| Vorbis stereo | 34.03 → 29.16 ms | −14.61% | 244 → 244 |
| Vorbis mono | 21.74 → 19.42 ms | −11.12% | 233 → 233 |
| AAC stereo | 37.27 → 32.52 ms | −12.00% | 1,335 → 32 |
| AAC mono | 26.68 → 23.84 ms | −10.71% | 1,432 → 21 |

Use `bash benchmarks/mp3/compare.sh /path/to/aac-capable-base /tmp/audio/aac AAC`. CI skips comparisons when the baseline lacks the corresponding decoder.

## P9: Ogg Opus

Same host and five-pair protocol. The baseline is the first local PCM decoder before in-place radix-3/5 transform stages. The candidate also includes SILK predictor and CELT folding fixes. Each run decodes 30 seconds at 48 kHz. These high-rate inputs primarily exercise CELT; they do not measure low-rate speech throughput.

| libopus input | Median before → after | Paired time change | Allocations before → after |
|---|---:|---:|---:|
| Stereo tones, 192 kb/s | 124.89 → 111.59 ms | −10.56% | 83 → 81 |
| Mono noise, 96 kb/s | 50.40 → 43.63 ms | −13.44% | 70 → 68 |

Run `bash benchmarks/mp3/compare.sh /path/to/opus-capable-base /tmp/audio/opus Opus` with two Opus-capable checkouts.

## Local paired runs vs `699dec7`

Windows/amd64, Go 1.27.0, Core i5-14600K. Median milliseconds per entire decode, five pairs with alternating execution order, `-test.cpu=1`. Use the standalone modules under `benchmarks/mp3` and `benchmarks/flac` with `-test.bench=Decode/Velora`. Each run uses `-test.benchtime=10x` for the 30-second synthetic MP3 streams, `1x` for external files. See the module READMEs for input preparation and measurement boundaries. External audio is not distributed. These are separate runs from the earlier peer comparisons.

| Input | Bytes | Before | After | Time change |
|---|---:|---:|---:|---:|
| FLAC 44.1 kHz / 24 | 50,893,686 | 153.042 | 104.636 | −31.6% |
| FLAC 96 kHz / 24 | 76,981,140 | 278.313 | 207.195 | −25.6% |
| FLAC 44.1 kHz / 16 | 36,097,193 | 181.820 | 135.281 | −25.6% |
| MP3 stereo S16 | 721,023 | 10.124 | 10.183 | +0.6% |
| MP3 mono S16 | 325,340 | 7.637 | 7.762 | +1.6% |
| MP3 song S16 | 9,584,893 | 154.927 | 144.859 | −6.5% |
| MP3 song F32 | 9,584,893 | 158.914 | 146.403 | −7.9% |

The FLAC decoder uses BMI2/LZCNT for bounded Rice batches and PCLMULQDQ/SSSE3 for long CRC spans. The MP3 AVX2 mid/side path is specific to joint stereo without intensity coding. Neither synthetic case demonstrates a speedup. A combined Huffman/power table and a sparse synthesis variant were discarded after mixed results. The 8/6 ms MP3 targets were not met. The non-seekable MP3 harness still measures three allocations: the reader, its interface wrapper and decoder state. Changing the harness to omit the first two would not be an equivalent improvement.

A later five-pair Rice unpacking run measured 102.66, 201.93 and 132.60 ms on the three FLAC inputs in table order. The 85 and 170 ms targets for 24-bit FLAC remain unmet.

## Native ARM64 and CI

[Run 51231572786](https://github.com/YHQY-Dev/velora/actions/runs/51231572786) on Linux ARM64 measured **the preceding revision**, not the new NEON kernels. MP3 went from 44.82 to 37.40 ms stereo and 27.02 to 23.06 ms mono. The new synthesis, rotation, LPC and stereo packing routines were checked under instruction emulation, not timed there. Native performance is pending CI.

The native amd64 and arm64 jobs run paired comparisons for MP3, FLAC, Vorbis, AAC and Opus when the baseline supports them. To reproduce locally with FFmpeg on PATH:

```sh
bash benchmarks/mp3/compare.sh /path/to/base /tmp/audio/mp3
bash benchmarks/mp3/compare.sh /path/to/base /tmp/audio/flac FLAC
```

FLAC uses 15 s of synthetic 96 kHz stereo 24-bit and 44.1 kHz mono 16-bit audio. Both workflows compare output sizes, timing, bytes and allocations; timing checks are not a replacement for PCM tests.
