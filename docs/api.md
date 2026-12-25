# Decoder contracts

## Ownership and output

`Open` and `OpenFloat32` start at the current input position and never close the input. Give each live decoder an independent cursor. Serialize calls on a single decoder. M4A, WebM, Matroska, ASF and DSF/DSDIFF detection need a seekable `io.ReaderAt` even with `SeekDisabled`, because demuxing requires random access. Format-specific constructors bypass signature detection. `Open` now accepts variadic options; when passing it to a function expecting a single-argument function, use a closure.

| Operation | Unit | Notes |
|---|---|---|
| `Decoder.Read([]byte)` | bytes | Interleaved U8 or signed little-endian 16/24/32-bit PCM. `Format()` describes these bytes. |
| `FloatDecoder.Read([]float32)` | samples | Interleaved, full scale 1. No normalization based on measured peaks, no automatic ReplayGain. |
| `SeekFrame(n)` | frames | Frame zero is the first playable sample in each channel. The exact end is valid. |
| `Info().TotalFrames` | frames | Negative when unknown. `Duration()` returns `(0,false)` for unknown or unrepresentable lengths. |

Always process the returned prefix before handling an error. Either output may end a read partway through a frame. For stereo, a float read returning 5 values yields two complete frames and the left sample of the next one. Do not discard that sample. A failed seek can move the source; seek again to a known valid frame or reopen before continuing.

`Info().SampleRate` is the PCM clock. `SourceRate` is the coded clock (AAC core rate or DSD bit rate where applicable). `BitsPerSample` describes source precision, not output storage. `TrimStart` and `TrimEnd` describe already handled frame counts, not further cuts; -1 means unknown. A zero bitrate means unknown. Ogg reports the current link. Unknown durations do not trigger a scan.

`Layout` is a WAVE speaker mask in ascending bit order. `Layout.Valid(Channels)` checks the count and known positions. `Layout.String()` returns ordered names such as `FL FR FC LFE SL SR`, or an empty string for unknown order. Do not infer a surround layout from channel count alone.

WAVE, FLAC, AIFF, ALAC, WavPack and APE convert integer values directly to float32. For IEEE float WAVE and WavPack, `OpenFloat32` bypasses integer conversion. Use `OpenWavPackCorrectedFloat32(wv, wvc)` for paired hybrid inputs. `Open` rounds to nearest even, saturates to S32 and maps NaN to zero. FLAC depths 4–32 are left-aligned in the next whole byte width. The 8-bit bias is removed before normalization. Float32 cannot distinguish all 32-bit integers. MP3, AAC, Opus, Vorbis, AC-3, E-AC-3 and WMA convert transform output before S16 packing; output peaks can exceed unity. The MP3-specific constructors additionally expose encoder metadata.

## Probe and select

`Probe(src, size)` uses `io.ReaderAt` from byte zero without changing the cursor. It limits header reads to 8 MiB. M4A, WebM and Matroska enumeration skips sample tables and media payloads. Some single-track formats reuse decoder initialization. `Supported` describes header-level support, not payload integrity. `FramesKnown` distinguishes a known length from `TotalFrames == -1`. `Duration` is a `time.Duration`; M4A uses the media clock before edits. Missing durations and bitrates are zero. Do not infer a frame count from a rounded duration. ADTS reports the core configuration; implicit HE-AAC may change both clock and channel count at `Open`.

AU with unknown data length and CAF with an unbounded final `data` chunk decode sequentially, even from a seekable source. `Info().TotalFrames` is `-1` and `Probe` reports `FramesKnown == false`. EOF inside a sample or an interleaved frame returns `io.ErrUnexpectedEOF`; consume any returned samples before handling the error.

`ProbeStream(src)` returns `(info, replay, err)`. Even after an error, read from `replay` rather than `src` to recover the consumed prefix. It retains up to 8 MiB of input and does not add random access or close the source. For M4A, WebM, Matroska, ASF and DSD, supply a complete random-access source to `Probe` instead. Keep the original handle for closing.

Use `WithTrack(track.Index)` with `Open` or `OpenFloat32`. Audio indices are zero-based in container order, including unsupported entries. M4A opens the first audio track by default; WebM and Matroska open the first supported one. ASF exposes only the first recognized WMA 1/2 stream. WebM/Matroska `Default` and M4A `Enabled` are different flags. `M4ATrackCount` counts audio tracks only; `OpenM4ATrack` opens one by index.

## Compressed packets

Use `github.com/YHQY-Dev/velora/v2/packets` to read access units instead of PCM. The caller owns the input. Copy packet bytes before the next call if retaining them.

- `OpenSpeex` reads a single Ogg Speex link, validates the identification and comment headers, and skips up to 64 extra headers. `Next` returns borrowed compressed bytes, the page granule (or -1) and EOS. `FrameSize` and `FramesPerPacket` describe nominal timing, not end trimming. This is a packet API only; neither PCM constructor decodes Speex.
- `OpenOpus` reads Ogg Opus. `Next` reports duration at 48 kHz and the page granule when known. Use `OpusPacket.Frames` for family 0 or `Mapping` and `StreamFrames` for family 1. Apply pre-skip, gain and end trimming after decoding.
- `OpenADTS` reads one raw block per frame and skips CRC words without verifying them. `OpenM4A` and `OpenM4ATrack` expose `Priming` and `Frames` without applying edits. A non-nil `Audio.ALAC` identifies Apple Lossless.

## Positioning

`SeekFrame(d, n)` works with either decoder family. For repeated calls, callers can assert `SeekableDecoder` or `SeekableFloatDecoder` directly. A pipe is never made seekable by buffering the whole stream. PCM WAVE, G.711 and AIFF seek directly. IMA and Microsoft ADPCM WAVE seek to a block and discard its prefix. `CodecALaw`, `CodecMuLaw`, `CodecIMA` and `CodecMSADPCM` produce S16 through `Open`. Other formats decode forward from a preceding checkpoint; even `SeekFast` can require replay from the beginning. The same policy applies to both outputs.

| Policy | Initial spacing relative to balanced | Checkpoint limit relative to balanced |
|---|---:|---:|
| `SeekDisabled` | no indexing | none |
| `SeekLowMemory` | 4× | roughly ¼ |
| `SeekBalanced` | 1× | 1× |
| `SeekFast` | ¼× | 4× |

Balanced limits: FLAC 4096, MP3 128, Vorbis and AAC-LC 64, single-stream Opus 18, multistream Opus and HE-AAC 4. The index is built lazily. MP3 stores the origin as a byte offset and allocates blocks of up to 32 compact checkpoints (24 bytes each) as needed. Each entry records a prior frame boundary with enough main data to reconstruct the 511-byte reservoir. A seek can read a few more coded frames, especially at low bit rates, but need not retain their payloads. The origin still counts toward the checkpoint limit. MP3 synthesis histories and the selected PCM or float buffer are allocated on the first synthesized frame, not by opening the decoder. MP3 and ADTS scans of at least eight seconds from the selected cursor enable an 8 KiB read-ahead buffer. Seekable MP3 also enables it during sustained decoding (earlier if the declared length exceeds eight seconds). Seekable native FLAC with a declared duration over eight seconds uses a 32 KiB frame buffer while keeping smaller binary-search probes. These buffers are separate from the index budget. Checkpoints use logical offsets excluding unread buffered bytes. Long streams discard alternate entries and double the spacing. Ogg needs a suitable page boundary; the nominal spacing is not a latency guarantee.

`WithIndexBudget(n)` reduces the count using estimated bytes per entry, rounded down to an even limit. A very small budget leaves only the origin or replay. It does not reserve memory or cap process RSS. Required codec history, sample tables, buffers, the initial state and allocator overhead are separate. Invalid options fail before consuming the source.

For long single-stream Opus, `WithSeekPolicy(SeekFast)` plus an explicit `WithIndexBudget(24 << 20)` permits up to 1,024 page histories instead of 72. Smaller explicit budgets reduce this limit (estimated 24 KiB per entry). The default policy and multistream limits are unchanged. This trades memory for repeated seeks, not for the first scan. The target is still exact.

### Reopening long Ogg Opus files

`BuildOpusIndex(src, size, 24<<20)` returns a disposable cache for a single Ogg Opus mapping-family-0 stream. It makes one full synthesis pass, saving only complete non-final page boundaries in CELT mode. Headers must end at a page boundary. The first eligible page must reach one second on the coded clock. Chained files, multistream, WebM and inputs without eligible pages are unsupported by this API; use `Open` instead. The budget covers serialized entries (24 KiB minimum, 24 MiB effective maximum), not peak heap during construction.

```go
// f is an immutable io.ReaderAt. Build once, outside the playback path.
index, err := velora.BuildOpusIndex(f, size, 24<<20)
if err != nil { return err }
// Reuse the bytes on later opens. Velora does not write any files.
d, err := velora.OpenIndexedOpus(f, size, index)
if err != nil { return err }
return d.SeekFrame(target)
```

`OpenIndexedOpus` reads the **entire encoded source** to check the digest before exposing a seekable S16 decoder. This avoids re-synthesizing the prefix, not linear input I/O. Keep the source open and immutable. Each decoder owns its own cursor and histories. Use only trusted, private caches: they contain audio-derived filter history, and the checksum is not authentication. Discard and rebuild after upgrades or on `errors.Is(err, velora.ErrOpusIndex)`. The cache is tied to the source, format revision, architecture, Go version and transform path; do not distribute it as a portable media format.

## Errors and tags

`velora.Check(src, opts...)` consumes a stream through the integer decoder and discards the output. On failure use `errors.As(err, &failure)` with `var failure *velora.DecodeError`. `failure.Frame` counts complete output frames before the failure, not the corrupt packet's file offset; `-1` means open failed. `errors.Is` still matches the underlying error. A clean EOF does not detect every shortened stream or PCM alteration. Use `VerifyFLAC` separately for its digest.

`ErrLimit` indicates a resource cap, `ErrRandomAccess` a missing input capability, `ErrTrackRange` an absent audio index. A negative selection is `ErrInvalidOption`. `IsInputError` identifies unclassified failures, not retryability.

Use `errors.Is`. `ErrUnknownFormat` denotes unrecognized input, `ErrUnsupported` a recognized but unsupported feature, `ErrCorrupt` invalid encoded structure, `ErrTruncated` an unexpected end (`io.ErrUnexpectedEOF`). Format-specific sentinels remain available. `io.EOF` is the normal end. `ErrFrameRange` and `ErrNotSeekable` are distinct. Underlying I/O failures need not belong to a codec category.

`metadata.Read(io.ReadSeeker)` reads from byte zero and attempts to restore the cursor even after failure. Call it separately, not concurrently with decoding. A supported but untagged file returns empty tags. The parser handles common ID3v1/v2.2–2.4 frames, FLAC pictures and comments, the first Ogg link's Vorbis/Opus/Speex/FLAC comments, trailing APEv2 text and front/back covers, RIFF/RF64 INFO, AIFF text and embedded ID3, and iTunes-style MP4 `ilst` fields. It does not decrypt or decompress ID3 frames or fetch external artwork. The first nonempty field wins; front artwork takes priority. Cover bytes are encoded data and untrusted. ReplayGain fields are strings, not an instruction to change playback volume. Parsing uses a 32 MiB input budget plus structural limits, not a decoded-image memory guarantee.

`metadata.ReadWithOptions(src, metadata.Options{AllPictures: true})` also collects supported embedded pictures in `Tags.Pictures`. `Cover` shares its bytes with the preferred entry. `SkipPictures` and `AllPictures` are mutually exclusive. `SkipPictures`, `SkipLyrics` and `SkipChapters` suppress the respective fields; inline data may still be read as part of a containing tag. `Tags.CueSheet` holds raw `CUESHEET` text, not a binary FLAC cue block.

`metadata.OpenCover(src, size)` accepts an `io.ReaderAt` containing a complete native FLAC or plain ID3v2.3/2.4 file. It returns a borrowed `*io.SectionReader`, MIME type and error. No embedded cover yields a nil section and nil error. Keep the source open. The scan skips FLAC image payloads and examines APIC headers in 512-byte chunks (64 KiB header limit; the final chunk can include some image bytes). Flagged ID3 tags or APIC frames are unsupported. Use `ReadWithOptions` with `SkipPictures` for the text-only pass.

## CUE, lyrics and chapters

`track.Open(d)` takes an integer `velora.SeekableDecoder` for the selected file. Its reader reports the track length, accepts track-relative `SeekFrame` calls and stops at the exclusive end. A final track with no explicit end requires a known file length. Do not share its underlying cursor concurrently. For separate files with identical PCM formats and channel order, concatenate the already-trimmed output (e.g. `io.MultiReader`); do not apply encoder delay twice.

ReplayGain also accepts legacy `RG_RADIO`, `RG_AUDIOPHILE`, `RG_PEAK`, spaced or hyphenated field names and decimal commas. `Peak(album)` returns a nonnegative linear peak; `Scale(album, preventClipping)` converts gain to a multiplier and optionally caps it using the matching peak when present. This neither normalizes samples nor guarantees protection when peak data is missing or inaccurate.

`cue.Parse` reads text AUDIO sheets. Resolve untrusted `Track.File` paths within the permitted library. `track.Frames(rate, total)` gives a half-open range `[start,end)` in that file. INDEX 00 stays with the preceding track; no silence is inserted.

`Tags.Artists` and `Tags.Genres` retain repeated fields, including NUL-separated ID3 artists and genres. `Tags.ParseCue()` parses the embedded text using the `cue` package without opening files. `ReplayGain.GainDB(album)` returns a finite dB value and a presence flag, with no track/album fallback. `Tags.Gapless` is nil unless a valid iTunSMPB prefix was found; its `Delay` and `Padding` are informational, not a request to trim output. MP4 `moov/udta/chpl` chapter lists (versions 0 and 1) use the next start as the end; the last end is -1.

`metadata.Read` returns raw lyrics, the first supported ID3 SYLT stream (millisecond timestamps) and ID3 CHAP timing with optional embedded TIT2. Use `metadata.ParseLRC(tags.Lyrics)` for timestamped text. Untimed lyrics remain in `tags.Lyrics`.

## Verification and release scope

`FFMPEG=ffmpeg go test -count=1 ./...` generates files for integer/float agreement, exact float seeks and tag interoperability. `go test -tags purego ./...` exercises scalar paths. [AIFF specification references](https://www.mmsp.ece.mcgill.ca/Documents/AudioFormats/AIFF/AIFF.html) describe the COMM and SSND conventions. The streaming reader requires COMM before SSND and accepts integer rates only. Floating-point input is distinct from floating-point output.

Raw Dolby and fixed-block WMA without a bit reservoir retain at most 512 checkpoints by default. Each point is budgeted at 344 bytes for Dolby (including dither state) or 56 bytes for fixed WMA. Variable-block or reservoir WMA retains up to 16 points by default, charging 312 bytes plus 12 bytes per channel per transform-frame sample and, for reservoir streams, 32 KiB per point. A budget below two points disables this index, not seeking. A cold seek can still require decoding the whole prefix.

TAK retains up to 128 frame offsets by default (estimated 24 bytes per point). It indexes validated frames, not untrusted sync patterns. Musepack SV8 replays entropy state but skips obsolete synthesis. M4A may read contiguous units together (up to 4 KiB per batch; larger packets read individually). For remote files wrap an immutable `io.ReaderAt` with `io.NewSectionReader`; HTTP validation, retries and caching remain caller responsibilities.

ALAC uses the required M4A sample table; APE and TTA use the file's frame table. These do not count toward the optional checkpoint budget. WavPack stores up to 128 block offsets by default (16 bytes each, subject to the index budget and seek policy). It scans headers from the preceding offset, not the audio payloads. Skipped blocks are not CRC-verified; read sequentially for full validation. Paired WavPack keeps an additional 8-byte offset per checkpoint. See [supported profiles](formats.md). Do not infer support for a codec from a container or from successful tag parsing.
