# Audio containers

## Ogg Vorbis → PCM

`velora.OpenOgg` and `velora.Open` accept non-seekable input. They read consecutive links with matching sample rates and channel counts. A seekable source enables sample-exact `SeekFrame`; backward seeks can reuse checkpoints at complete page boundaries. Pages are checked before packets are exposed. The reader tracks serial number, sequence and continuation flags, and limits reassembled packets to 16 MiB.

The [Vorbis I specification](https://xiph.org/vorbis/doc/Vorbis_I_spec.html) defines codebook assignment, floor reconstruction, residue decoding, channel coupling and block transitions. Velora uses a half-length complex FFT with phase rotations to evaluate the inverse MDCT, tested independently against the cosine sum. Both floor types and all three residue types are supported. The output follows Vorbis channel order (up to eight channels); verification has focused on mono and stereo. Floor 0 has synthetic filter tests only; the FFmpeg matrix exercises floor 1. The decoder assumes an initial PCM position of zero and trims the last block using the EOS granule; arbitrary splice offsets are not handled.

## Ogg Opus → PCM

`velora.OpenOgg` and `velora.Open` decode family 0 and family 1 (up to eight channels in WAVE order) to S16LE at 48 kHz. They apply pre-skip, Q8 output gain and final granule trimming. Checkpoints preserve CELT overlap, pitch and energy histories, SILK predictors, resampling state and the granule clock. This is a file decoder, not a network jitter buffer: it does not recover dropped packets, synthesize packet loss concealment or handle arbitrary channel mappings.

The implementation follows [RFC 6716](https://www.rfc-editor.org/rfc/rfc6716) and the hybrid folding correction in [RFC 8251 §9](https://www.rfc-editor.org/rfc/rfc8251#section-9). SILK uses fixed-point pitch and LPC feedback followed by polyphase resampling. CELT uses pulse-vector decoding, folding, a mixed-radix inverse transform and overlap synthesis. Hybrid frames share the range decoder. Numerical codebooks, probabilities and resampling constants come from RFC 6716 Appendix A; see [COPYING](../internal/opus/COPYING). No external codec is required at runtime.

An external check used FFmpeg's libopus decoder on 30 two-second files: mono and stereo, tone, sweep and seeded noise, at 12/24/48/64/96 kb/s per channel. All PCM lengths matched; whole-file signal-to-error ratios were 38.19–105.92 dB. This does not establish bit-exact output or RFC test-vector conformance.

## AAC-LC and HE-AAC → PCM

`velora.OpenADTS` accepts sequential input. `velora.OpenM4A` requires `io.ReaderAt` and a byte length. Automatic M4A detection looks for `ftyp` on a seekable `io.ReaderAt`. The core handles one or two channels and 1024-sample blocks. First-unit SBR activates 2048-frame stereo output at twice the core rate, with PS reconstruction or mono duplication where appropriate. HE checkpoints preserve QMF and PS state. ADTS preserves encoder delay and padding. A single normal-speed M4A edit selects the playable interval, rounded to the nearest sample at the movie time scale. Without an edit the decoder emits all coded samples. AAC checkpoints save the ADTS byte position or the remaining M4A sample table. LC checkpoints retain one compressed unit and its initial noise seed to reconstruct the trailing overlap. Vorbis similarly replays one packet without a left neighbor. Both fall back to a history snapshot if it costs less.

### Exact seek cost

If the Ogg headers end at a complete non-final page, the initial index entry saves its byte offset and cursor at frame zero. This entry survives thinning, so a rewind reuses the existing setup rather than retaining a second decoder. The remaining Ogg and AAC index entries are built during reads. Entries are at least one second apart initially and recorded only after draining a complete AAC unit or the last packet of a complete Ogg page. At 64 entries (18 for single-stream Opus, 4 for multistream Opus or HE-AAC) the index discards alternate states and doubles the spacing. Binary search selects the nearest earlier checkpoint, followed by decoding to the requested frame. A seek before the first entry restarts at the original offset. Chained Ogg links discard the previous index rather than retaining unbounded setup tables. Cold seeks and streams without suitable page boundaries can still require full replay. No index is built for pipes.

The frequency-band boundaries and code length/symbol order in `internal/aac/iso.go` are derived from ISO/IEC 14496-3:2009, subpart 4, tables 4.129–4.141 and 4.A.1–4.A.12. Each Huffman entry is `length*512 + symbol` in increasing binary-fraction order. The decoder reconstructs prefix trees, expands spectral tuples, applies pulse data, inverse quantization, perceptual noise substitution, mid/side and intensity stereo, then temporal noise shaping. Sine and Kaiser-Bessel derived windows are computed from their definitions. The transform and overlap buffers are per channel. Downsampled SBR, coupling elements, program configurations and 960-sample frames are outside this subset.

## Compressed packet APIs

Import `github.com/YHQY-Dev/velora/packets`. The caller owns the input. Copy packet bytes before the next call if they need to outlive it.

- `OpenOpus(io.Reader)` reads Ogg Opus mapping families 0 and 1. `Next` validates framing and returns a complete compressed packet, its duration at 48 kHz, end flag and page granule where known. Apply pre-skip, end trimming and gain **after** decoding. Use `OpusPacket.Frames` for family 0 only. For family 1, read `Mapping()` and call `StreamFrames` on the remaining bytes for each stream, setting `last` only on the final one.
- `OpenADTS(io.Reader)` reads a single AAC-LC raw data block per transport frame. CRC words are skipped, not verified. `OpenM4A(io.ReaderAt, size)` uses `stsd/esds`, `stsc`, `stsz` and `stco` or `co64` to locate access units in `mdat`. Only unencrypted, non-fragmented single-track files are accepted. The returned `*packets.Audio` has `ALAC == nil` for AAC-LC; otherwise `ALAC` describes the Apple Lossless configuration and `stts` supplies block durations. This replaces the pre-release `*packets.AAC` type. ALAC accepts regular blocks of up to 65,536 samples with an optional short last block. Neither reader applies edit lists, priming or padding, or synthesizes PCM. Both expose `Next() ([]byte, error)`. The M4A reader exposes the simple edit as `Priming` and `Frames`; only the root PCM API applies it.

References: [RFC 3533](https://www.rfc-editor.org/rfc/rfc3533), [RFC 7845](https://www.rfc-editor.org/rfc/rfc7845), [RFC 6716 §3](https://www.rfc-editor.org/rfc/rfc6716#section-3), ISO/IEC 13818-7, 14496-3 and 14496-12.

## Checks

Offline tests include generated data and RFC 9639 Appendix D examples. `FFMPEG=ffmpeg go test -run TestContainerFFmpeg -count=1 .` additionally checks stereo ADTS, trimmed M4A and Vorbis PCM within one signed 16-bit unit, Ogg Opus duration, replay and a 20 dB signal-to-error floor for low-rate sweeps and a 60 dB floor for correlated CELT bursts and saturated peaks (libopus float output converted to S16), and byte-identical AAC access units before and after remuxing M4A to ADTS. This requires FFmpeg with libvorbis, libopus and AAC encoding enabled. No audio fixture or external decoder is linked into Velora.
