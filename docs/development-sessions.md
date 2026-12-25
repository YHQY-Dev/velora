# 六阶段开发记录（未发布）

本地 Windows AMD64、i5-14600K、Go 1.27.0、FFmpeg 9.0.2。以下为开发测量，不是跨机器性能承诺。输入文件和外部工具不进入仓库。

## 1. 现有格式

- 192 kHz 六声道：FLAC、ALAC 24 位和 WavPack 32 位对照 FFmpeg 完整整数输出及非对齐定位窗口。HE-AAC 使用 `VELORA_HE` 中十个 SBR/PS 向量与五个 ADTS 重封装测试，沿用现有解码范围。
- WMA2 新增 64、96、128、192 kb/s 生成样本，逐声道浮点差分及随机定位；位储备和变长块仍是合成验证，不替代第三方编码器样本。
- DSD 打开时只读结构，首次实际读取或定位才加载滤波历史；检查 DSF 和 DSDIFF 缺失音频时的错误。未改变滤波系数。

## 2. 流式处理

`ProbeStream` 将有效字节与同次返回的错误分开，回放时先交付前缀，再返回源错误。连续 100 次空读且无错误返回 `io.ErrNoProgress`。此策略不为阻塞中的 `Read` 设置超时，也不改变直接 `Open` 的输入协议。`TestStreamFaultReplay` 覆盖断流、精确头边界、随机短读及 EOF 同次到达。

## 3. 定位

Vorbis 快速跳过时仅在索引所需的页尾做完整合成以重建右窗，丢弃不可信的左侧输出。复用现有索引预算与稀疏化策略。AAC 可在当前缓冲区直接前进；多声道 Opus 使用实际包长度，保留目标之后的 PCM，首个页索引计入 pre-skip。

```sh
FFMPEG=ffmpeg VELORA_LATENCY=full go test ./tests -run '^TestSeekLatency$' -v -count=1 -timeout=1h
```

`short` 测 18 秒，`full` 依次测 30、60、180 分钟。固定种子的 48 kHz 单声道噪声、`SeekFast`、新解码器首次跳到 99%，再做 100 次确定性往返。计时含读取首帧，不含编码、打开和 OS 冷缓存；输入读取量按逻辑字节单独排序。Windows 计时分辨率会影响亚毫秒结果。延迟测试不代替独立的 PCM 一致性检查。

| 180 分钟 | 首跳 | P50 | P95 | P99 | P95 输入字节 |
|---|---:|---:|---:|---:|---:|
| MP3 | 1.942 s | 3.55 ms | 7.09 ms | 10.16 ms | 276672 |
| AAC ADTS | 3.249 s | 9.62 ms | 17.56 ms | 18.69 ms | 560481 |
| Opus | 9.222 s | 106.90 ms | 204.42 ms | 283.31 ms | 1705786 |
| Vorbis | 0.150 s | 0.52 ms | 1.05 ms | 1.72 ms | 534089 |

首跳仍可能遍历整个前缀，尤其是 Opus。没有以近似预测状态换取更短时间。

## 4. 元数据

新增重复歌手/流派、数值增益、文本 CUE、iTunSMPB 和 MP4 Nero 章节。对文件开头无额外标签标志的 ID3v2.3/4，使用跳过选项时按帧读取，跳过不需要的图片、歌词或章节。其他布局保留整标签解析限制。见 [API](api.md)。

## 5. 新编码

WAVE/AU G.711 A-law 和 μ-law、WAVE IMA ADPCM。十组单/双声道夹具对照 FFmpeg S16，另测分块、随机定位和浮点读取。部分 FFmpeg 输出包含填充；IMA 比较按 `fact` 有效帧数截取。仅支持标准单/双声道 4 位 IMA WAVE，不包含其他厂商的 ADPCM 变体。WavPack 校正流已有独立 API，未重复实现。未新增 Speex、DTS 和 WMA Pro。

## 6. 热点优化

```sh
go test ./tests -run '^$' -bench '^BenchmarkVoiceDSD$' -cpu=1 -benchtime=400ms -count=3 -benchmem
```

同轮优化前后交替三次，预热后复用解码器从零读到尾。组合 CPU profile 中 IMA `next` 和 DSD `filter` 分别占 47.97% 和 34.46% 的采样。IMA 将逐项移位的有符号差值预计算到 89×16 表，DSD 按四路累加 25 个抽头。两者使用可移植 Go，不新增汇编。

| 工作负载 | 优化前中位数 | 优化后中位数 | 优化后分配 |
|---|---:|---:|---:|
| IMA 双声道 32×1024 字节 | 427.22 µs | 366.41 µs | 0 B/op |
| DSF 双声道 8195 帧 | 253.74 µs | 190.10 µs | 0 B/op |

IMA 的基线是本次新实现的初版，不是已发布版本。未在 ARM64 原生机器测量，不据此推断 NEON 加速比。

## 追加开发：文件扫描、语音格式和变换计算

### 定位与读取量

MP3 和 ADTS 需要扫描至少 8 秒时，使用 8 KiB 预读合并连续的小读取。查询检查点位置时扣除未消费的字节，真实跳转时丢弃缓冲。保持前缀回放和短流首次打开行为，不放弃 MP3 位储备或 AAC 噪声历史。Ogg 字节读取停在半帧时，前跳先补齐该帧，以免整段退化为普通 PCM 读取。

`BenchmarkColdScan` 用 36 秒单声道噪声文件，计时包括打开和跳到第 35 秒，不包括生成文件。每轮 3 次，取三轮中位数。MP3 底层读取 2925 → 40 次，6.67 → 0.29 ms；ADTS 3283 → 42 次，10.51 → 2.83 ms。`TestScanCursor` 用顺序解码结果对照八次往返，每次读取 16131 字节。

本轮另将三个 180 分钟 `TestSeekLatency` 用例并行启动，各做一次首跳和 100 次往返。与上面的串行结果负载不同，不能直接计算加速比。首跳逻辑字节数仍接近全部前缀，收益主要来自减少调用次数，不是常数时间定位。

| 编码 | 99% 首跳 | 首跳字节 | P95 | P99 |
|---|---:|---:|---:|---:|
| MP3 | 97.34 ms | 85540864 | 0.53 ms | 0.71 ms |
| AAC ADTS | 890.39 ms | 96206848 | 4.80 ms | 5.27 ms |
| Opus | 10.70 s | 75687873 | 242.62 ms | 279.68 ms |

### 语音格式

- Microsoft ADPCM (`CodecMSADPCM`) 与 IMA 共用 WAVE 块边界、`fact`、截断检查和定位逻辑。支持单/双声道 4 位数据和文件内系数表。增加两组 FFmpeg 完整 S16 差分、分块输入、浮点和随机定位；独立手写块覆盖自定义系数、负数取整、短尾块和错误预测器。
- `packets.OpenSpeex` 解析单个 Ogg Speex 逻辑流并提供压缩包和页时间戳。`metadata.Read` 解析其注释。8/16/32 kHz × 单/双声道六组分块包拼接与 FFmpeg 直接提取相同。没有 Speex PCM 解码、合成或定位。差分测试要求 FFmpeg 带 `libspeex`。

### 变换与 PCM

对 Opus 扫描采样，`unrank` 自身占 15.55%，`Plan.Inverse` 累计占 8.36%，其中 `combine` 累计占 4.52%。两脉冲直接求解与无分支符号实验未给整段定位带来稳定收益，移除实验实现，保留枚举测试。混合基 FFT 将旋转系数按蝶形计算次序预排，三轮交替中位数，960 点逆变换 2083 → 2016 ns，480 点 958.2 → 939.6 ns，120 点 224.9 → 223.4 ns。仅代表微基准。现有 AMD64 优化路径和 `purego` 的 Float16 / Float24 转换短测分别为 183.5 / 1552 ns、223.8 / 2090 ns，本轮未新增汇编。

## 第六至第九阶段：定位、内存、并发和发布前验证

Windows AMD64，i5-14600K，Go 1.27.0。以下是本地结果，不能代替候选提交上的原生双架构 CI。

### 第六阶段：Opus 可复用索引

`VELORA_LATENCY=full VELORA_OPUS_CACHE=1 go test ./tests -run '^TestSeekLatency$/^libopus$/^10800s$' -v -count=1`（设置 `FFMPEG`）。沿用第五阶段 3 小时单声道输入，24 MiB 预算。首次构建 8.922 s，缓存 13,084,257 B；复用时完整读取并校验编码输入、加载历史合计 71.05 ms，之后定位 99% 并获取首帧 3.67 ms（28,267 B）。100 次往返 P50/P95/P99 为 6.38/13.35/15.01 ms，P95 输入 113,343 B。计时后将 100 个 1,023 字节窗口与独立顺序解码逐字节比对。数据来自本地热文件缓存，不计缓存文件的持久化和读取；首次无缓存仍需线性推进解码状态。

### 第七阶段：MP3 主数据回放与 FLAC 32 位打包

- MP3 索引每项只存 3 个 int64，用上一组完整主数据和本组前缀重建位储备。`BenchmarkLibraryMemory/MP3` 与本阶段前的同输入二进制交替三轮，每轮 3 次，分配 117,370 → 50,730 B/op，21 → 16 次，读取量均为 1,177 次；耗时中位数 93.72 → 94.80 ms，不主张提速。`TestMP3ReservoirReplay` 覆盖 4 档采样率、3 档预算和低码率反复跳转。
- `go test ./internal/flac -run '^$' -bench '^BenchmarkPackStereo$' -benchtime=250ms -count=3`：每块 4096 帧，独立双声道，32 位打包中位数 37,684 → 673 ns，24 位 767 → 757 ns。仅是打包内核，不是整曲速度。`TestStereoDepthEdges` 覆盖 33 位 side、尾部和输出边界；`TestFLAC32Stereo` 在支持 32 位编码的 FFmpeg 上验证精确 PCM 和定位。

### 第八阶段：并发及长时间回放

`go test ./tests -run '^$' -bench '^BenchmarkParallelDecode$' -cpu=1,4,8 -benchtime=500ms -count=3`。共享只读压缩数据、每个 worker 独立打开并解码 5 秒。下表是 PCM 总吞吐量中位数，不是单路速度。

| 格式 | 1 路 MB/s | 4 路 MB/s | 8 路 MB/s | 1 → 8 路分配次数/次 |
|---|---:|---:|---:|---:|
| MP3 | 676.71 | 2552.31 | 3914.13 | 10 → 10 |
| FLAC 24 | 1411.18 | 5623.40 | 9484.05 | 13 → 13 |
| Opus | 155.50 | 597.43 | 992.26 | 36 → 36 |

`LONG_STREAM=1 VELORA_SOAK=1` 下 FLAC、MP3、Opus 分别 15 分钟 × 8 遍并做冷定位，保留堆变化 +2,216、−79,088、−70,952 B。负值受 GC 影响，不能当作节省的内存量。

### 第九阶段：候选验收

- 本地曲库只读抽检 84/84，83 条 FLAC 整数精确、84 条浮点对照；另测 3,000 条 WavPack 语音。仓库不包含曲库或索引。
- 常规和 `purego` 全量、Go 1.20.14 无 CGO 检查、针对性 Race、138 个矩阵及启动基准、Linux ARM64 和 386 交叉编译。`apidiff -m -incompatible` 与 v2.1.0 对照未发现不兼容项。
- `FuzzOpusIndex` 重算校验和后覆盖缓存解析和恢复，35 秒 890,765 次；`FuzzMatrix` 111,182 次。均为短时本机结果。

## 第五阶段：专辑播放与 Opus 定位（基线 `27c5fa2`）

Windows AMD64，单声道 48 kHz，`VELORA_LATENCY=full go test ./tests -run '^TestSeekLatency$/^libopus$/^10800s$' -v -count=1`，设置 `FFMPEG`。同机重新测量基线，未直接使用前期 12.33 s 的结果。每行各一次 99% 冷跳、100 次往返；输入量、延迟各自排序。

| 配置 | 首次定位 | P50 | P95 | P95 输入 |
|---|---:|---:|---:|---:|
| 基线 SeekFast | 8.945 s | 105.74 ms | 204.63 ms | 1,705,786 B |
| 新版 SeekFast | 8.758 s | 100.80 ms | 196.13 ms | 1,705,786 B |
| 新版另设 `VELORA_OPUS_DENSE=1` | 9.064 s | 5.85 ms | 21.59 ms | 205,043 B |

最后一行通过 `WithIndexBudget(24<<20)` 增加可选历史，不代表进程内存上限。三者冷跳均读取 75,687,873 字节。未绕过预测状态，冷跳仍线性扫描。CELT 脉冲成本按相邻中点和剩余预算分别预计算，`BenchmarkOpusScan` 以 60 秒片段冷跳至 59 秒，三轮各 16 次中位数 47.90 → 46.78 ms。四维和八维尾部缓存试验收益不稳，未保留。

`TestOpusDenseHistory` 比对 96 秒顺序 PCM 和两档预算下的随机跳转；`TestGaplessJoin` 将三个 Xing/Info 片段拼接，对照逐段独立裁剪的输出，不涉及硬件播放时序。`TestCuePlayback` 验证 24 位立体声分轨、短读、相对定位与拼接；`TestDecodeDiagnostic` 检查截断和开流错误。`TestOpenCover` 对 2 MiB FLAC 和 APIC 图片验证探查读取量不超过 2 KiB，且不改变源游标。

## 稳定性与原生计算验证（基线 `0f8344a`）

### 差分与流式分配

- 192 kHz 六声道无损对照直接使用编码前的 59,520 帧整数 PCM，避免外部解码器成功退出但返回空数据。IMA 按 `fact` 截断后用独立的逐样本计算检查 FFmpeg 的两种舍入方式；Velora 仍须逐字节符合分项移位算法。FFmpeg 4.2.2 和 9.0.2 均通过 `TestVoiceReference` 和 `TestHighRateSurround`。
- Windows AMD64，`bash benchmarks/mp3/compare.sh <baseline> <output> MP3`，五轮交替，双声道 36,288 → 4,162 B/op，单声道 20,032 → 4,161 B/op，均由 5 降到 3 allocs/op。配对耗时中位数分别为 -1.53%、-2.14%。只代表不带 Xing 的顺序 S16 解码，且复用了已预热的工作区。首次读取、并发实例或 GC 清空 `sync.Pool` 后仍可能分配；不是峰值内存。可定位及浮点解码不借用该池。

### 播放压力

- `TestPlaybackStress` 对 MP3、FLAC、AAC、Opus、Vorbis 各运行四个独立游标，每个做 192 次随机及正反向短拖动，逐字节对照顺序输出；另测空读、分片、最后一次同时返回数据和 EOF。使用 `go test -race -run '^(TestPlaybackStress|TestPipeLifetime|TestShortForwardSeek)$' ./internal/layer3 ./tests` 复测，需要 `FFMPEG` 和支持 race 的编译环境。
- `LONG_STREAM=1 VELORA_SOAK=1` 下，FLAC、Ogg FLAC、MP3、Vorbis、Opus、AAC 各读取 8 遍 15 分钟音频。预热后 7 遍累计分配 5,400–22,232 字节，未观察到自动 GC，强制回收后最大净增长 3,264 字节。这是测试进程统计，不是单解码器内存上限。
- `VELORA_LATENCY=full` 的 30、60、180 分钟 × 四种格式均完成。下表为本轮开发期间的 180 分钟采样，99% 冷跳后 100 次往返，含读出首个样本；非隔离计时，不作为回归阈值。

| 格式 | 冷跳 | 热跳 P95 | 输入 P95 |
|---|---:|---:|---:|
| MP3 | 54.4 ms | 0.97 ms | 278,528 B |
| ADTS AAC | 878.5 ms | 4.87 ms | 565,248 B |
| Vorbis | 212.4 ms | 1.58 ms | 534,089 B |
| Opus | 12.33 s | 228.54 ms | 1,705,786 B |

Opus 跳包仍需推进预测状态。上述长距离定位仅测延迟与输入量，不能代替短曲逐样本对照。

### ARM64

FLAC 的前 12 个 LPC 系数按需预载，MP3 单次遍历合成窗的 32 个输出，Opus、AAC、Vorbis 共用的逆变换按四个复数蝶形展开。Linux ARM64 交叉构建及三个内核的指令模拟对照通过，模拟不提供真实性能数据。`benchmarks/kernels.sh` 在同一原生运行器上交替测量两个检出版本各三轮，输出 `results/kernels/`。

两轮 GitHub Linux ARM64 原生测量均与 `0f8344a` 配对，整段解码为五轮配对变化中位数（负值表示耗时降低）。[首轮](https://github.com/YHQY-Dev/velora/actions/runs/51689512758) MP3 合成窗微基准降低约 1.2%，但双声道完整解码慢 1.74%。`9ce0fc4` 将偶矩阵镜像行折叠为相邻通道的和差乘加，[复测](https://github.com/YHQY-Dev/velora/actions/runs/51690220622) 12、24、32 个活跃频带的合成耗时均降低约 6.3%。

| 复测格式 | ARM64 双声道 | ARM64 单声道 |
|---|---:|---:|
| MP3 | -3.76% | -3.37% |
| FLAC | -19.57% | -25.45% |
| AAC | -3.07% | -5.50% |
| Vorbis | -1.14% | -0.77% |
| Opus | -0.20% | -0.34% |

两轮运行器的绝对时间不同，FLAC 首轮整段耗时仅降低约 8.2%。只比较同一运行器内的配对结果，不将单轮幅度外推到其他机器。复测 AMD64 的 MP3 双声道和单声道分别降低 1.89%、0.91%，两种架构的顺序 MP3 均由 5 降至 3 allocs/op。
