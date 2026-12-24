# Development log after P19

## P20 — bounded seek memory

The previous audio jobs failed on both Linux architectures: the FLAC encoder used 4608 rather than 1024 samples per block, raising workspace allocation from 25,059 to 96,736 bytes. Pin and verify the fixture block size without changing the budget. Then replace bulky AAC and Vorbis history snapshots with reconstruction from the last compressed unit, bound the heavy predictor histories separately, and measure the space/seek trade-off on the same workload. Keep the PCM comparison byte-exact against uninterrupted decoding.

[Measured report](../../benchmarks/audio/results/p20.md), same Windows i5-14600K setup as P19. Indexed live bytes, P19 → P20: MP3 61,592 → 54,696; Vorbis 844,688 → 372,576; AAC 607,628 → 149,264; Opus 903,632 → 404,840. All six measured streams had zero remaining allocations after the first read. This is not a promise for arbitrary page sizes. MP3 retains up to 128 reservoirs. Trade-off: MP3 seek P50 rose from 109 to 157 µs, Opus from 1.31 to 2.44 ms and P99 from 4.07 to 6.06 ms. AAC and Vorbis kept their density. The Opus history cap favors memory; revisit it with playback latency data.

## P21 — decode cost

Profile the 30 s Opus stream first: unrank, rotation, mixed-radix combine and synthesis dominate the decoder samples. Optimize arithmetic and memory access before adding architecture-specific variants. Compare identical inputs against the P20 binary and require exact seek and reference tests. Review the other codecs for shared hot paths.

The new mixed-radix operations apply only to CELT, not AAC or Vorbis. Carry adjacent rotations in registers, hoist pitch taps and separate the two transitions from the constant-filter region. Rejected a branch for zero coordinates in PVQ unranking: the first combined build regressed to 78.55 ms vs 76.99 ms. [Three alternating pairs](../../benchmarks/audio/results/p21.txt), `-cpu=1 -benchtime=15x`, P20 → P21b median 76.58 → 73.69 ms, 115,976 bytes and 15 allocations unchanged. This is a modest result, not the tentative 55 ms target. No speed claim for other codecs.

## P22 — streaming and reliability

Exercise short reads, EOF delivered with data, non-seekable input, truncation, tiny output buffers and concurrent independent decoders. Compare bytes with the uninterrupted path, including at page boundaries. Recheck long-stream behavior and error propagation before adding more surface area.

The generated 24-bit WAVE exposed a real gap: FFmpeg writes WAVEFORMATEXTENSIBLE. Accept the PCM GUID, validate extension length, valid bits and speaker count, and preserve container width. All six generated streams passed one-byte input and 16 concurrent independent readers, with the last read returning data and EOF together. CI now runs these under the race detector; local Windows lacks GCC. Prefix cuts are termination checks, not a requirement to reject all shorter streams.

## P23 — comparison before API review

Re-run isolated peer benchmarks and quantify differences in PCM representation, initialization, throughput and memory. Check long uninterrupted input separately from repeated playback. Use these results to decide which output and seeking contracts need discussion before implementing public changes.

`FFMPEG=ffmpeg LONG_STREAM=1 go test -count=1 -run '^TestLongStream$' -timeout 15m -v .` generated separate 900 s stereo files at 48 kHz. All seven paths passed nine non-monotonic seeks to eight PCM probes, including after index thinning. WAVE, FLAC, MP3, Vorbis, Opus and M4A returned 43,200,000 frames. ADTS returned 43,201,536 (no edit list). This checks positioning against the first pass, not independent conformance. See [peer results](../../benchmarks/audio/README.md#p23-synthetic-comparison).

## P24 — AAC before the API review

AAC remains slower than its peer. CPU samples point to vectors, escape handling and repeated gain exponentiation. Preserve the checked tree as oracle; test every prefix and bit offset plus truncated escapes. Re-run paired AAC timings before deciding whether to keep the change. Then review output representation and error contracts before adding new entry points.

[Rotated AAC results](../../benchmarks/audio/results/p24.txt), same machine, `BenchmarkAudio/AAC/Velora/Full -cpu=1 -benchtime=45x`, three rounds. Median 16.76 ms (`audio`, P23), 14.38 ms (`p24`, cached gains and signed prefix), 13.50 ms (`p24b`, bounded escape word). This cuts wall time by 19.5% without changing 127,296 B/op or 13 allocs/op. The 12 ms target remains open. All prefix positions, short escapes, long ADTS/M4A seeks, default and scalar reference checks passed locally. No public interface changed.

## P25 — public API decisions (implemented)

See [decoder contracts](../api.md) for the implemented interfaces, checkpoint policies and separate metadata reader. The design decisions were:

- Keep `Open` and byte-oriented integer PCM for lossless depth and `io.Reader` composition. Decide whether `OpenFloat32` should expose native, unclipped interleaved float samples for all codecs. Do not route lossy codecs through S16 first. Specify samples vs frames for short and unaligned reads.
- Separate stream information (codec, container, channels, rate, optional playable frame count) from output format and codec-specific metadata. An unknown length is not an empty file. Do not scan to EOF at open.
- Keep exact positioning optional. Decide whether to offer index memory policies: the measured Opus memory/latency trade-off is significant. Define behavior on out-of-range seeks and after errors.
- Preserve underlying I/O errors and distinguish unsupported formats, corruption, truncation and normal EOF with `errors.Is`. Test both byte and float paths before adding new formats.

## P26 — AIFF and release checks

AIFF and uncompressed AIFF-C exercise the API with signed 8-bit sources, big-endian integers, byte-swapped PCM, partial valid widths and channel-interleaved output. TestFloatFiles covers eight generated file types, four policies and non-sequential positioning. TestFFmpegTags covers six generated containers. Locally the decoder and metadata fuzz targets ran 3,496,630 and 3,655,039 executions, respectively. Go 1.20.14 and the current toolchain, scalar builds, disabled AVX2/BMI2, vet, Linux/ARM64 vet and Windows/386 builds passed.

Still unverified locally: native ARM64 and race jobs, official conformance suites and multi-hour playback. This log records measured cases, not certification. Next format candidates are ALAC in M4A, WavPack and APE. Require independent format documentation and PCM reference tests before advertising any of them.
