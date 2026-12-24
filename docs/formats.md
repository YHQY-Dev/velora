# Formats and limits

Support depends on the encoded profile, not the file extension. See [track selection](api.md#probe-and-select) and [Layer III implementation](../internal/layer3/README.md).

| Input | Decoding scope |
|---|---|
| RIFF/RF64 WAVE | Integer, IEEE float, G.711 A-law/μ-law, and mono/stereo 4-bit IMA ADPCM (`0x11`, complete four-byte groups per channel) or Microsoft ADPCM (`0x02`, coefficient pairs from `fmt `). Both honor `fact` trim. `Open` saturates float input to S32; `OpenFloat32` preserves overshoots. |
| AIFF/AIFC | Integer PCM with a supported byte order and an integral rate. |
| AU, CAF, Wave64 | Integer PCM, plus G.711 A-law/μ-law for AU. CAF requires packed interleaved LPCM. AU size `0xffffffff` and CAF final data size `-1` stream to EOF without seeking. Wave64 requires a known length. |
| FLAC | Native and Ogg. `VerifyFLAC` checks the native STREAMINFO digest separately. |
| MP3 | MPEG Layer III, including usable Xing/Info gapless tags. |
| M4A | Nonfragmented, unencrypted AAC or ALAC; one normal-speed edit. |
| ADTS | AAC-LC or HE-AAC. LC: 1–6 or 8 channels; HE: mono/stereo core. |
| Ogg | Vorbis, Opus or FLAC. Chained links require compatible PCM formats. Speex is supported only by `packets.OpenSpeex` and `metadata.Read`, not PCM decoding. |
| WebM, Matroska | Opus or Vorbis, tracks before clusters. No encrypted content or timestamp reconstruction. |
| ASF | Experimental WMA 1/2, mono or stereo at 8–48 kHz. No DRM, multi-span audio spread, WMA Pro, Voice or Lossless. |
| AC-3, E-AC-3 | Experimental raw syncframes with CRC verification. Single independent program, not dependent extensions, Atmos rendering or audio inside MPEG-TS. |
| WavPack | Lossless, hybrid base and paired correction streams. Use `OpenWavPackCorrected` for a sidecar. |
| APE, TTA | Supported Monkey's Audio profiles and unencrypted integer TTA1. |
| TAK, Musepack | TAK codec 2 mono/stereo; Musepack SV8 with declared length. |
| DSF, DSDIFF | Raw DSD only; 24-bit PCM at one eighth the bit rate. |

## Container limits

- **Ogg** supports sequential input and consecutive links with matching sample rate and channel count. Reassembled packets are limited to 16 MiB. Vorbis retains Vorbis channel order (up to eight channels) and assumes an initial PCM position of zero. Opus mapping families 0 and 1 produce 48 kHz PCM in WAVE order with pre-skip, gain and final trimming applied. No packet loss concealment.
- **ASF and raw Dolby** build sparse checkpoints during decoding for fixed-block WMA without a bit reservoir and for independent AC-3/E-AC-3 frames. They restore noise state and replay one unit to reconstruct overlap. Variable-block or reservoir WMA saves overlap, exponent and window history, noise position and any partial frame bits at sparse superframe boundaries. Without a usable checkpoint it replays from the origin. No bounded-latency guarantee; a late cold seek may decode the whole prefix. A file's decoded length need not be known at open. Dithered coefficients may differ from another decoder.
- **WebM and Matroska** read blocks in file order and handles unlaced, fixed, Xiph and EBML lacing. Positive `DiscardPadding` applies to the last packet in the block. Unknown-sized clusters, content encodings and timeline discontinuities are unsupported.
- **M4A** accepts up to 256 audio tracks. A single normal-speed edit selects the playable interval; without one, all coded samples are emitted. ALAC supports blocks of up to 65,536 samples and a shorter final block.
- **AAC** uses 1024-sample core blocks. Channel configuration zero requires a supported standard program configuration in the decoder configuration or first ADTS unit. HE-AAC supports explicit same-rate SBR in M4A and double-rate SBR signalled in the first unit. ADTS retains encoder delay and padding.

`Probe` checks headers only. Decode sequentially to validate the payload.
