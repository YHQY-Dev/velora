# Velora

[English](README.md) · [Apache-2.0 许可证](LICENSE) · [第三方许可与源码分发要求](docs/release.md#distribution)

Velora 使用 Go 1.20+ 将音频文件或网络流解码为 PCM，不依赖 CGO 或音频设备。1.0 版提供稳定的公共 Go API。详见 [v1.4.0 发布前验证](docs/v1.4.0.md)、[v1.3.0 支持范围](docs/v1.3.0.md)、[播放辅助接口](docs/playback.md)及[历史版本说明](docs/release.md)。

```sh
go get github.com/YHQY-Dev/velora@v1.3.0
```

`velora.Open(src)` 根据文件头识别 AIFF/AIFF-C、RIFF/RF64 WAVE、原生及 Ogg FLAC、WavPack、Monkey’s Audio、MP3、ADTS AAC、Ogg Vorbis 和 Ogg Opus。另支持 TTA1、TAK 编码模式 2（单声道和立体声）、Musepack SV8、CAF、Wave64 和 AU。M4A（AAC 或 ALAC）、未压缩 DSF/DSDIFF 及 WebM（Opus 或 Vorbis）需要随机访问，其余格式可从管道读取。DSD 以比特率的 1/8 输出 24 位 PCM。参见 [TAK 的 MPL-2.0 分发要求](internal/tak/NOTICE)及 [Musepack 的 MIT/BSD 声明](internal/musepack/NOTICE)。也可以直接使用 `OpenWAVE`、`OpenFLAC`、`OpenMP3` 或 `OpenOgg`。

```go
// src 为 io.Reader，dst 为接收原始 PCM 的 io.Writer。
d, err := velora.Open(src)
if err != nil {
    return err
}
fmt.Println(d.Format())
_, err = io.Copy(dst, d)
return err
```

输出保留采样率和声道数，按声道交错排列。整数无损格式保留原始位深。8 位为无符号整数；16、24、32 位为小端有符号整数。输入源由调用者关闭。

- **TTA1（实验性）**：`Open` 支持未加密的 8/16/24 位整数流、逐帧 CRC 和索引定位。
- **CAF / Wave64 / AU（实验性）**：`Open` 支持已知数据长度的 8/16/24/32 位整数 PCM。另见[播放辅助功能及限制](docs/playback.md)。
- **ALAC（实验性）**：`OpenM4A` 默认选择首条音轨，`OpenM4ATrack` 可按从零开始的音轨编号选择。支持 1～8 声道。常规包时长固定，最后一包可以更短；使用 MP4 采样表定位。
- **WavPack**：标准 16 位单声道及立体声无损 PCM 纳入正式支持范围。其他整数位深、最多 8 声道、浮点及混合模式仍属实验性支持。混合模式仅打开基础流为有损输出，通过 `OpenWavPackCorrected(wv, wvc)` 或 `OpenWavPackCorrectedFloat32(wv, wvc)` 传入配对校正文件可恢复无损音频。不支持 WavPack 内封装的 DSD。定位从稀疏索引开始扫描块头，只解码目标块。
- **Monkey’s Audio（实验性）**：`OpenAPE` 支持带定位表的 3.99 版 16/24 位单声道或立体声文件，主要验证了 16 位立体声 Normal 模式。
- **AIFF / AIFF-C**：`OpenAIFF` 支持最高 32 位整数 PCM，包括 `NONE` 和 `sowt`。要求整数采样率且 COMM 位于 SSND 前。输出按字节对齐，`Info()` 提供源文件的有效位深。
- **WAVE**：读取首个 PCM 或 IEEE 浮点数据块，跳过未知块及填充。支持 [WAVEFORMATEXTENSIBLE](https://learn.microsoft.com/en-us/windows/win32/api/mmreg/ns-mmreg-waveformatextensible) 整数 PCM，保留容器位宽和声道顺序。32/64 位浮点默认饱和转换为 S32LE，`OpenFloat32` 输出不限幅。RF64 使用 `ds64` 的数据长度。
- **FLAC**：依据 [RFC 9639](https://www.rfc-editor.org/rfc/rfc9639) 实现，支持 1～8 声道、恒定值、原始采样、固定预测和 LPC。逐帧验证 CRC-8 和 CRC-16。如需额外校验整个音频流的 MD5，可从文件开头调用 `velora.VerifyFLAC(src)`；未提供摘要时返回 `ErrNoFLACDigest`。
- **MP3（实验性）**：支持 MPEG-1/2/2.5 Layer III 的 9 种采样率（8～48 kHz），单声道、立体声、中侧与强度立体声，CBR 和 VBR，输出有符号 S16LE。`OpenMP3` 返回的解码器可通过 `Metadata()` 读取 Xing、Info 或 VBRI 的帧数和字节数。有效的 LAME 或兼容标签会触发无缝裁剪。暂不支持自由码率和 CRC 校验。
- **Ogg Vorbis（实验性）**：支持 Floor 0/1、Residue 0/1/2，按 Vorbis 声道顺序输出 S16LE，校验页 CRC，按结束页的采样位置裁剪。支持同采样率、同声道数的链式播放，以及可跳转输入上的精确定位（复用已解码页的检查点）。不支持多流复用。另支持 Ogg FLAC 1.0 映射。30 秒立体声合成音频解码耗时 **15.33 ms**，详见[测试方法](docs/performance.md)。

- **AAC（实验性）**：通过 `OpenADTS(src)` 或 `OpenM4A(readerAt, size)` 解码 1–6 或 8 声道 AAC-LC。支持非分片 M4A 的单段正常速率编辑。可跳转输入通过稀疏检查点精确定位。首个访问单元带 SBR 时支持 HE-AAC v1/v2，按双倍采样率输出立体声（无 PS 的单声道复制到两侧）。M4A 显式指定同速率 SBR 时改用降采样输出。不支持多声道 HE 或 DRM。[SBR/PS 来源](internal/aac/he/NOTICE)。

- **Ogg Opus（实验性）**：`OpenOgg` 可解码 SILK、CELT 和混合模式，输出 48 kHz S16LE（映射族 0 或 1，最多 8 声道，WAVE 声道顺序），自动跳过编码前延迟、应用增益并裁剪尾部。30 秒立体声合成音频解码耗时 **75.78 ms**，详见[测试方法](docs/performance.md)。

`packets` 子包提供 `OpenOpus`（Ogg）、`OpenADTS` 和 `OpenM4A`（非分片 AAC 或 ALAC）。它们返回**压缩包，不是 PCM**。详见[格式范围和验证方式](docs/containers.md)。

[FLAC 性能复测](docs/performance.md)：在 i5-14600K 上，两个 24 位 FLAC 样本的完整解码耗时从 `816c7b7` 的 103.50 / 203.41 ms 降至 **93.94 / 162.76 ms**。

[资源与精度报告](docs/performance.md)区分累计分配、GC 后存活内存、进程峰值和 CPU 时间，并记录首包、定位和播放延迟。30 秒立体声合成音频通过 `Open` 完整解码，Vorbis 的堆分配从 248 次降至 49 次，Opus 从 80 次降至 18 次。[复现与导出 JSON、CSV、Markdown](benchmarks/audio/README.md#resource-reports)。

[六种格式横向测试](benchmarks/audio/README.md)涵盖完整解码、首次输出、内存分配、定位和 FFmpeg 校验。配对测试中，解码 30 秒立体声合成 AAC-LC 耗时 **16.13 ms**；在此前的统一入口对比中，AAC 仍明显慢于 gen2brain/aac。

输入可跳转时，先用 `s, ok := d.(velora.SeekableDecoder)` 判断能力，再调用 `s.SeekFrame(n)`。位置从 0 开始，单位是采样帧而不是字节。例如 `int64(d.Format().SampleRate)` 对应第 1 秒。WAVE 直接定位；定长块原生 FLAC 可二分探测帧头；MP3、Vorbis 和 AAC-LC 会跳过不必要的合成。Opus 和 HE-AAC 首次远跳仍可能需要从头解码。`metadata.Read` 新增 APEv2 文本和封面读取。详见[定位和精度实测](docs/performance.md)。

## 浮点输出、定位和标签

`OpenFloat32` 支持所有已支持格式。`Read` 返回交错采样值个数，不是字节数或采样帧数。满幅值为 1。有损格式直接输出量化前的浮点采样，不经过 S16 舍入或裁剪。Float32 无法保留所有 32 位整数的低位，需要逐位无损时使用 `Open`。

```go
d, err := velora.OpenFloat32(src, velora.WithSeekPolicy(velora.SeekBalanced))
if err != nil { return err }
info := d.Info()
if duration, known := info.Duration(); known { fmt.Println(duration) }
buf := make([]float32, 4096)
n, err := d.Read(buf) // 即使 err 非空，也要先处理 buf[:n]
```

`Info()` 描述输入流。`TotalFrames == -1` 表示未知，不是空文件。两个入口都不会为了获取时长扫描全部音频。两种解码器都可调用 `velora.SeekFrame(d, frame)`，不可定位时返回 `ErrNotSeekable`。策略包括 `SeekDisabled`、`SeekLowMemory`、`SeekBalanced`（默认）和 `SeekFast`。`WithIndexBudget(bytes)` 为检查点设置正数预算目标，不是进程内存上限。使用 `errors.Is` 匹配 `ErrUnknownFormat`、`ErrUnsupported`、`ErrCorrupt`、`ErrTruncated` 或 `ErrFrameRange`。详见 [API 约定](docs/api.md)。

需要描述性标签时，单独导入 `github.com/YHQY-Dev/velora/metadata`，打开解码器前调用 `tags, err := metadata.Read(file)`。读取后恢复文件位置，返回封面编码数据、歌词和 ReplayGain 文本，不自动调整音量。

在 i5-14600K 上，将 30 秒合成 MP3 解码为 S16LE，立体声 CBR 耗时 **7.35 ms**，单声道 VBR 耗时 **5.26 ms**，每个不可跳转的合成音频流有 3 次堆分配。此前 P10 测试中，11 段 30 秒真实音乐的[解码耗时中位数](docs/performance.md)为 **10.47 ms**，比 `3aa5b4b` 降低 **30.8%**，比同轮测试的 go-mp3 优化分支 `04b83ab` 降低 **15.5%**。参见 [Go 解码器对比、FFmpeg 验证和已知差异](benchmarks/mp3/README.md)。

在 i5-14600K 上测试三首立体声 FLAC，优化后解码速度为 `8b11b3d` 的 **1.27～1.32 倍**。其他 Go 解码器对比、FFmpeg 命令行参考值和复现方法见[基准说明](benchmarks/flac/README.md)。

## 本地开发

使用 Go 1.20 或更高版本，在仓库根目录运行：

```sh
go test ./...
go vet ./...
```

模块边界、采样约定和解码器测试要求见[设计与开发规范](docs/design.md)。
