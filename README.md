# Velora

[简体中文](README.zh-CN.md) · [Apache-2.0](LICENSE) · [Third-party licenses and source obligations](docs/release.md#distribution)

Velora decodes audio files and streams to PCM in Go 1.20+ without CGO or an audio device. Version 1.0 stabilizes the public Go API. See [v1.4.0 pre-release validation](docs/v1.4.0.md), [v1.3.0 coverage](docs/v1.3.0.md), [playback helpers](docs/playback.md) and [previous releases](docs/release.md).

```sh
go get github.com/YHQY-Dev/velora@v1.3.0
```

`velora.Open(src)` detects AIFF/AIFF-C, RIFF/RF64 WAVE, native and Ogg FLAC, WavPack, Monkey's Audio, MP3, ADTS AAC, Ogg Vorbis and Ogg Opus by signature. It also detects TTA1, TAK codec 2 (mono/stereo), Musepack SV8, CAF, Wave64 and AU. M4A (AAC or ALAC), raw DSF/DSDIFF and WebM (Opus or Vorbis) require random access. DSF/DSDIFF is decimated to 24-bit PCM at 1/8 of the DSD bit rate. See [TAK MPL-2.0 obligations](internal/tak/NOTICE) and [Musepack MIT/BSD notices](internal/musepack/NOTICE). Other formats can be read from a pipe. Use `OpenWAVE`, `OpenFLAC`, `OpenMP3` or `OpenOgg` when the format is known.

```go
// src is an io.Reader; dst is an io.Writer that accepts raw PCM.
d, err := velora.Open(src)
if err != nil {
    return err
}
fmt.Println(d.Format())
_, err = io.Copy(dst, d)
return err
```

PCM is interleaved at the original rate and channel count. Integer lossless codecs retain their bit depth. Eight-bit samples are unsigned; 16-, 24- and 32-bit samples are signed little-endian integers. The caller owns the input stream.

- **TTA1 (experimental)**: `Open` reads unencrypted 8/16/24-bit integer streams with frame CRC and indexed seeking.
- **CAF / Wave64 / AU (experimental)**: `Open` reads fixed-length 8/16/24/32-bit integer PCM. See [playback helpers and limits](docs/playback.md).
- **ALAC (experimental)**: `OpenM4A` reads the first sound track; `OpenM4ATrack` selects by zero-based sound index. ALAC supports 1–8 channels with regular packet durations and an optional short last packet. Seeking uses the MP4 sample table.
- **WavPack**: the supported profile is standard 16-bit mono/stereo lossless PCM. Experimental extensions include other integer widths, up to eight channels, IEEE float and hybrid streams. Use `OpenWavPackCorrected(wv, wvc)` or `OpenWavPackCorrectedFloat32(wv, wvc)` with a matching correction file; base-only hybrid output is lossy. No WavPack DSD. Seeking scans block headers from a sparse index and decodes the target block.
- **Monkey's Audio (experimental)**: `OpenAPE` reads 3.99 mono/stereo 16/24-bit streams with an embedded seek table. The best-tested profile is 16-bit stereo, Normal.
- **AIFF / AIFF-C**: `OpenAIFF` reads integer samples up to 32 bits, including `NONE` and `sowt`, with integral rates and COMM before SSND. Output is byte-aligned; `Info()` reports the valid source depth.
- **WAVE**: reads the first PCM or IEEE float data chunk, skipping unknown chunks and padding. [WAVEFORMATEXTENSIBLE](https://learn.microsoft.com/en-us/windows/win32/api/mmreg/ns-mmreg-waveformatextensible) integer PCM preserves container width and channel order. 32/64-bit IEEE float maps to saturated S32LE or unclipped float32 via `OpenFloat32`. RF64 uses the `ds64` data size.
- **FLAC**: [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639), 1–8 channels, constant, verbatim, fixed and LPC subframes. Checks CRC-8 and CRC-16 before releasing each frame. For a separate full-stream MD5 check, call `velora.VerifyFLAC(src)` from the beginning. A missing checksum returns `ErrNoFLACDigest`.
- **MP3 (experimental)**: MPEG-1/2/2.5 Layer III at nine rates from 8 to 48 kHz, mono, stereo, mid/side and intensity stereo, CBR or VBR, S16LE output. Call `Metadata()` on the decoder returned by `OpenMP3` for Xing, Info or VBRI frame and byte counts. Valid LAME or compatible tags enable gapless trimming. No free format or CRC verification.
- **Ogg Vorbis (experimental)**: floor 0/1, residue 0/1/2, S16LE in Vorbis channel order, page CRC validation and final granule trimming. Same-format chained links and exact frame seeking are supported; backward seeks can reuse page checkpoints. No multiplexing. Ogg FLAC mapping 1.0 is handled separately. The [30-second stereo benchmark](docs/performance.md) took **15.33 ms**.
- **AAC (experimental)**: AAC-LC (1–6 or 8 channels) via `OpenADTS(src)` or `OpenM4A(readerAt, size)`. Non-fragmented M4A supports a single normal-speed edit. Seekable streams use sparse checkpoints for exact positioning. HE-AAC v1/v2 with first-unit SBR outputs double-rate stereo (mono duplicated without PS). An explicit same-rate SBR extension in M4A selects downsampled output instead. No DRM or multichannel HE. [SBR/PS attribution](internal/aac/he/NOTICE).

- **Ogg Opus (experimental)**: `OpenOgg` decodes SILK, CELT and hybrid packets to 48 kHz S16LE (family 0 or family 1 up to 8 channels in WAVE order). It applies pre-skip, output gain and end trimming. The [30-second stereo benchmark](docs/performance.md) took **75.78 ms**.

The `packets` subpackage exposes `OpenOpus` (Ogg), `OpenADTS` and `OpenM4A` (non-fragmented AAC or ALAC). These return **compressed packets, not PCM**. See [container scope and verification](docs/containers.md).

[Paired FLAC measurements](docs/performance.md): the two 24-bit FLAC streams went from 103.50 / 203.41 ms on `816c7b7` to **93.94 / 162.76 ms** on an i5-14600K.

The [resource and accuracy report](docs/performance.md) distinguishes cumulative allocation, live heap, process peak and CPU time, and measures startup, seek and playback latency. For 30 seconds of synthetic stereo audio decoded via `Open`, Vorbis dropped from 248 to 49 heap allocations and Opus from 80 to 18. [Reproduce and export JSON, CSV or Markdown](benchmarks/audio/README.md#resource-reports).

The [six-format comparison](benchmarks/audio/README.md) covers full decode, first output, allocations, seeking and FFmpeg checks. The paired 30-second stereo AAC-LC benchmark took **16.13 ms**; in the earlier auto-detected comparison AAC was still substantially slower than gen2brain/aac.

On seekable input, use `s, ok := d.(velora.SeekableDecoder)` and check `ok` before calling `s.SeekFrame(n)`. The absolute position counts sample frames, not bytes: `int64(d.Format().SampleRate)` is one second. WAVE seeks directly. Fixed-block native FLAC can probe frame headers; MP3, Vorbis and AAC-LC skip synthesis where possible. Opus and HE-AAC can still need full replay on cold seeks. [Format limits and APEv2 tags](docs/api.md). See [seek and accuracy measurements](docs/performance.md).

## Float output, seeking and tags

`OpenFloat32` works across all supported formats. `Read` counts interleaved samples, not bytes or frames. Full scale is 1. Lossy decoders bypass S16 rounding and clipping; float32 may not preserve every low bit of 32-bit integer sources. Use `Open` for exact integer samples.

```go
d, err := velora.OpenFloat32(src, velora.WithSeekPolicy(velora.SeekBalanced))
if err != nil { return err }
info := d.Info()
if duration, known := info.Duration(); known { fmt.Println(duration) }
buf := make([]float32, 4096)
n, err := d.Read(buf) // process buf[:n] even when err != nil
```

`Info()` describes the input; `TotalFrames == -1` means unknown, not empty. Neither entry point scans the audio for duration. `velora.SeekFrame(d, frame)` supports both APIs, returning `ErrNotSeekable` if unavailable. Policies are `SeekDisabled`, `SeekLowMemory`, `SeekBalanced` (default) and `SeekFast`. `WithIndexBudget(bytes)` is a positive checkpoint target, not a total memory cap. Use `errors.Is` with `ErrUnknownFormat`, `ErrUnsupported`, `ErrCorrupt`, `ErrTruncated` or `ErrFrameRange`. See [API contracts](docs/api.md).

For optional descriptive tags, import `github.com/YHQY-Dev/velora/metadata` and call `tags, err := metadata.Read(file)` before opening a decoder. It restores the cursor and returns encoded cover bytes, lyrics and ReplayGain text without applying gain.

On an i5-14600K, decoding 30 seconds of synthetic MP3 to S16LE took **7.35 ms** for stereo CBR and **5.26 ms** for mono VBR, with 3 heap allocations per non-seekable synthetic stream. In the earlier P10 run across 11 thirty-second music excerpts, [median decode time](docs/performance.md) was **10.47 ms**, down **30.8%** from `3aa5b4b` and **15.5%** from the optimized go-mp3 fork `04b83ab`. See [Go decoder comparisons, FFmpeg checks and known differences](benchmarks/mp3/README.md).

On three stereo files the optimized FLAC decoder ran **1.27–1.32×** as fast as `8b11b3d` on an i5-14600K. See [measurements and reproduction steps](benchmarks/flac/README.md) for Go peers and the separate FFmpeg CLI comparison.

## Development

Use Go 1.20 or newer. From the repository root:

```sh
go test ./...
go vet ./...
```

See [Design and development rules](docs/design.md) for module boundaries, sample conventions and how to test a new decoder.
