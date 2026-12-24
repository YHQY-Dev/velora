# v2.2 开发审计：解码、流式和定位

基线 `3983c9c`（v2.1.0）。本轮检查探测与解码衔接、定位一致性和解码热点，不是全格式认证。

## 复测

在 Git Bash 中将 `FFMPEG` 指向本地 FFmpeg 可执行文件，`VELORA_VECTORS` 指向包含 `luckynight.ape` 的测试向量目录。缺少这些变量时，相应矩阵子测试会跳过，检查 `-v` 输出。

```sh
go test ./tests -run '^(TestCodecMatrix|TestProbeStreamMatrix|TestFloatReferenceMatrix|TestWMAHistorySeek|TestOpusFirstPageSeek|TestTTAFrameReuse)$' -count=1 -v
go test ./tests -run '^$' -bench '^BenchmarkStreamStartup$' -cpu 1 -benchtime=150ms
LONG_STREAM=1 go test ./tests -run '^TestLongStream$/^(TTA|Opus|WMA2|CAF)$' -count=1
go test ./tests -run '^$' -bench '^BenchmarkCodecMatrix$' -cpu 1 -benchtime=60ms
VELORA_LIBRARY=/path/to/collection VELORA_LIBRARY_FFMPEG="$FFMPEG" \
  go test ./tests -run '^TestLocalLibrary$' -count=1 -v
```

- 分块流：18 条路径通过 `ProbeStream → Open`，完整 PCM 与文件解码一致；另外 6 条（M4A AAC/ALAC、Matroska Opus/Vorbis、WMA 1/2）要求随机访问，检查错误类型和原始字节回放。结果只覆盖矩阵中的编码配置。
- 加上 `VELORA_LIBRARY_DEEP=1`，对 FLAC 和 MP3 再用新解码器从尾部开始定位，另外对 FLAC 的浮点定位窗口进行精确检查；配合 `VELORA_LIBRARY_FFMPEG` 可逐样本对照 FLAC float32。只从本机目录读取，不将源文件或解码结果写入仓库。测试失败时日志可能包含本地路径，请勿直接公开。
- 本地曲库：顺序解码后按末窗口、1/4、约 3/4、1/2、开头往返定位，与独立游标顺序读取的窗口比较。少于 8 帧只测开头。3,000 个 WavPack 语音文件和 6 个 FLAC/APE 向量全部通过；这不是 3,006 种不同编码配置。
- `VELORA_LIBRARY_FFMPEG` 可选。单/双声道、16/24 位输出的 PCM、FLAC、ALAC、APE、TTA、TAK、WavPack 比较完整 S16LE/S24LE 摘要。上述 6 个向量全部符合并通过，语音集未启用外部对照。另一次本地深度检查通过 84/84 个双声道输入：34 个 16 位和 49 个 24 位 FLAC 的完整整数 PCM 摘要、float32 样本和定位窗口均一致，1 个 MP3 的左右声道 float32 信噪比分别为 123.17、123.15 dB。该检查不验证声道标签或采样率。
- 浮点对照：AC-3、E-AC-3、WMA、MP3、AAC、Opus 及单/双声道 Vorbis，按首条音轨直接比较 FFmpeg F32LE，不重采样或对齐偏移。选择单轨、声道顺序和裁剪约定一致的文件。要求长度一致、非空、每声道 SNR ≥ 40 dB 或 RMS 误差 ≤ 1e-7；生成矩阵要求 60 dB 或相同绝对误差，11 条双声道输入均通过。

## 性能与后续

Windows AMD64，i5-14600K，Go 1.27.0，FFmpeg 9.0.2。24 条矩阵输入各测 Probe、Decode、First、ColdSeek、WarmSeek。60 ms 短测只用于选取热点：APE 使用独立长样本，不能直接按整文件耗时和 2.56 秒生成输入排名。基线 APE CPU 采样中 `adaptive.filter` 自身占 40.51%。

对 `luckynight.ape`，用 `-bench '^BenchmarkCodecMatrix$/^APE$/^(Decode|WarmSeek)$' -cpu 1 -benchtime=3x` 交替运行基线与优化版各三轮。中位数：完整解码 402.96 → 269.43 ms，热定位 11.35 → 7.42 ms；分别保持 309 和 8 次分配。仅代表该样本和机器。

TTA、Opus 使用同样的交替方式，`-benchtime=250ms`，报告三次中位数：

| 路径 | 基线 ms | 修改后 ms |
|---|---:|---:|
| TTA Decode | 6.694 | 4.565 |
| TTA ColdSeek | 1.231 | 0.844 |
| TTA WarmSeek | 1.935 | 1.318 |
| Opus ColdSeek | 4.052 | 4.091 |
| Opus WarmSeek | 0.940 | 0.933 |

TTA 同一压缩帧内往返无需额外源读取。Opus 的 30%/90% 定位耗时基本不变，热定位从 1 次分配降到 0 次。按编码时钟判断首个检查点，避免预跳过使首个整秒页错过索引；代价是该样本完整解码分配量约 75.3 → 96.0 kB。`TestOpusFirstPageSeek` 单独检查第二页定位读取量。

`BenchmarkStreamStartup` 模拟不定长分块，不含网络等待。CAF 的探测加首帧读取 4223 → 133 字节，分配量 20200 → 1704 B/op；AIFF 86 → 58 字节，19720 → 1224 B/op。PCM 矩阵检查首帧不多读。TTA、Opus、WMA2 和 CAF 各 900 秒的顺序与跳转对照通过。

WMA 变长块和位储备测试用 ASF 包装的合成静音块，检查多次恢复、尾部长度、低预算回退及大预算读取量；另用非零内部状态验证快照不共享可变数组。这不等于验证真实编码器的全部窗口组合。待验证：真实变长 WMA、多声道曲库、慢速网络和原生 ARM64 性能。Linux ARM64 仅在本地交叉编译，原生验证由 CI 执行。
