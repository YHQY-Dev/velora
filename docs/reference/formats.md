# Formats and limits

Support applies to the profiles below, not every file with a matching extension. See [container details](containers.md) and [Layer III implementation](layer3.md).

| Input | Decoding scope |
|---|---|
| RIFF/RF64 WAVE | Integer and IEEE float. `Open` saturates float input to S32; `OpenFloat32` preserves overshoots. |
| AIFF/AIFC | Integer PCM with a supported byte order and an integral rate. |
| AU, CAF, Wave64 | Fixed-length integer PCM. CAF requires packed interleaved LPCM. |
| FLAC | Native and Ogg. `VerifyFLAC` checks the native STREAMINFO digest separately. |
| MP3 | MPEG Layer III, including usable Xing/Info gapless tags. |
| M4A | Nonfragmented, unencrypted AAC or ALAC; one normal-speed edit. |
| ADTS | AAC-LC or HE-AAC. LC: 1–6 or 8 channels; HE: mono/stereo core. |
| Ogg | Vorbis, Opus or FLAC. Chained links require compatible PCM formats. |
| WebM | Opus or Vorbis, tracks before clusters. No encrypted content or timestamp reconstruction. |
| WavPack | Lossless, hybrid base and paired correction streams. Use `OpenWavPackCorrected` for a sidecar. |
| APE, TTA | Supported Monkey's Audio profiles and unencrypted integer TTA1. |
| TAK, Musepack | TAK codec 2 mono/stereo; Musepack SV8 with declared length. |
| DSF, DSDIFF | Raw DSD only; 24-bit PCM at one eighth the bit rate. |

AAC, multichannel and hybrid modes, uncommon containers and legacy formats have narrower test coverage than basic PCM and stereo lossless paths. `Probe` checks headers only. Decode sequentially to validate the payload.
