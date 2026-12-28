# DeepSeek ASR OpenAI Adapter

[English](CONFIG_en-US.md) · **简体中文** · [日本語](CONFIG_ja-JP.md) · [한국어](CONFIG_ko-KR.md) · [Русский](CONFIG_ru-RU.md)

[首页](README_zh-CN.md) · **配置与接口** · [工作原理](DEVELOPMENT_zh-CN.md) · [更新日志](CHANGELOG_zh-CN.md)

## HTTP API

除 `/health` 外，请求都要带 `Authorization: Bearer <密钥>`。使用客户端时，请看[如何设置客户端并试转写](README_zh-CN.md#连接客户端)。

| 请求 | 用途 |
| --- | --- |
| `POST /v1/audio/transcriptions` | 以 `multipart/form-data` 提交 `model=deepseek-asr` 和一个 `file` |
| `GET /v1/models` | 列出模型 |
| `GET /v1/key/check` | 联网检查密钥和余额是否可用，不发送音频 |
| `GET /health` | 仅检查本地服务，无需密钥 |

`response_format` 默认为 `json`，设为 `text` 只返回正文。不支持流式输出、时间戳或字幕。DeepSeek 自动识别语种，适配器不会转发 `language`、`prompt` 和 `temperature`。

## 配置文件

先打开主程序旁的 `config.yaml`。如果那里没有配置文件，程序会在当前工作目录查找。也可以用 `--config 路径` 指定文件。相对路径以配置文件所在目录为准。

[配置模板](../../config.example.yaml)中，以 `#` 开头的行是说明，下一行才是要改的设置。保留原有缩进，修改冒号右边的值，保存后重启。省略的设置会使用默认值。例如，要切换到中文，把 `language: en-US` 改为 `language: zh-CN`。

停服后加 `--check` 可离线检查配置、端口和解码器。`--check-key` 会联网检查密钥和余额。Docker 修改配置后用 `docker compose up -d --force-recreate` 重新创建容器。Linux 常驻运行可参考 [systemd 服务示例](../../deploy/linux/deepseek-asr-openai-adapter.service)。

### 程序与文件

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `language` | `en-US` | 终端、日志和错误提示的语言，另可选 `zh-CN`、`ja-JP`、`ko-KR`、`ru-RU`。不影响语音识别 |
| `data_dir` | `data` | 日志与统计目录。每个实例须使用独立目录，避免互相覆盖统计。Docker 单实例建议保留默认值 |
| `temp_dir` | `""` | 音频临时目录。留空使用系统临时目录 |
| `cleanup_stale_temp` | `true` | 启动或自检时清理本程序遗留的闲置工作区 |
| `log_to_file` | `true` | 按日写入 `data_dir/logs/` |
| `log_retention_days` | `7` | 日志保留天数，含当天，1–3650 天 |

### 监听与密钥

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `listen` | `127.0.0.1:8000` | 监听地址，可用 `--listen` 临时覆盖 |
| `auth.mode` | `passthrough` | 客户端密钥透传；`fixed` 由服务端提供上游密钥 |
| `auth.adapter_key` | `""` | 固定模式下的客户端访问密钥 |
| `auth.deepseek_api_key` | `""` | 固定模式下的 DeepSeek 密钥，仅保存在服务端 |
| `auth.check_on_start` | `true` | 固定模式启动时检查密钥和余额，失败仅警告 |

默认 `passthrough` 模式下，配置里的两个密钥都要留空。使用 `fixed` 时，替换下方两个占位符，客户端只拿 `adapter_key`。两个密钥必须不同，各用 1–4096 个可见 ASCII 字符，不能含空格。

```yaml
auth:
  mode: fixed
  adapter_key: "REPLACE_WITH_RANDOM_LOCAL_TOKEN"
  deepseek_api_key: "REPLACE_WITH_DEEPSEEK_KEY"
```

### 本地音频输入

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `ffmpeg_path` | `""` | 填 FFmpeg 可执行文件的路径或它所在的目录，不填版本号。留空自动查找 |
| `audio_track_index` | `0` | 音轨索引，从 0 开始。切换音轨需 FFmpeg |
| `passthrough_ogg_opus` | `false` | 直传单片内的单流 Ogg Opus，限音轨 0。保留标签，双声道只识别左声道 |

使用随包附带的 FFmpeg Lite 时，`ffmpeg_path` 留空即可。要手动指定路径，按下表修改这一行，行首不要缩进。Windows 路径用单引号，避免反斜杠被当成转义符。

| 使用方式 | 配置示例（选一行） |
| --- | --- |
| 自动查找 | `ffmpeg_path: ""` |
| Windows：指定文件 | `ffmpeg_path: 'D:\FFmpeg\bin\ffmpeg.exe'` |
| Windows：指定目录 | `ffmpeg_path: 'D:\FFmpeg\bin'` |
| Linux：指定文件 | `ffmpeg_path: '/usr/bin/ffmpeg'` |

程序先检查指定路径，再查找主程序所在目录，最后查找系统 `PATH`。在 Windows 的每个目录里，先找 `ffmpeg.exe`，再找 `ffmpeg-lite.exe`。

### 发送给 DeepSeek 的音频

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `upstream_audio_format` | `wav` | 单声道 PCM16 WAV 或 `ogg_opus`（需 `libopus`） |
| `wav_sample_rate_hz` | `16000` | WAV 采样率，可选 8000、16000、22050、24000、32000、44100、48000 Hz |
| `opus_bitrate_kbps` | `32` | Opus 码率，1–256 kbps |
| `opus_vbr` | `false` | Opus 默认使用固定码率，设为 `true` 则使用可变码率 |

### 录音限制与分片

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `max_upload_mb` | `200` | 文件大小上限（MiB） |
| `max_duration_seconds` | `3600` | 录音时长上限（秒） |
| `chunk_seconds` | `120` | 单片 1–120 秒，最大 8 MiB |
| `silence_search_start_seconds` | `20` | 搜索起点距分片上限的秒数 |
| `silence_search_end_seconds` | `5` | 搜索终点距分片上限的秒数 |
| `preprocess_timeout_seconds` | `180` | 解码、分片和编码的时限（秒） |
| `processing_timeout_seconds` | `1200` | 上传完成后的总时限（秒），含预处理、识别和重试 |

两个静音搜索参数均为 0–120 秒。启用搜索时，起点偏移须大于终点偏移。两者都设为 `0`，或起点偏移大于等于实际分片时长上限时，适配器按上限切分。例如，只改 `chunk_seconds: 6`，60 秒录音会切成 10 片。

### 本地并发与重试

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `max_concurrent_requests` | `2` | 转写与密钥检查共享的并发数 |
| `max_queued_requests` | `8` | 排队上限，0 禁用排队 |
| `queue_timeout_seconds` | `30` | 排队时限（秒） |
| `max_parallel_chunks` | `5` | 全局分片并发数，1–50 |
| `upstream_timeout_seconds` | `120` | 单片单次请求时限（秒） |
| `max_retries` | `2` | 仅重试 `429` 和 `503`，0 禁用 |

### 日志、用量与费用

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `log_requests` | `true` | 统计用量，记录每次请求的文件格式、大小、预处理和识别耗时。开启 `log_to_file` 后同步写入每日日志 |
| `show_transcription` | `false` | 在控制台显示最终转写正文 |
| `log_transcription` | `false` | 将最终转写正文写入每日日志，需开启 `log_to_file` |
| `persist_stats` | `true` | 开启 `log_requests` 时，将累计统计保存到 `data_dir/stats.json`。`version` 记录上次写入时的程序版本，只接受 `vX.Y.Z` 格式的字符串 |
| `price_cny_per_hour` | `0.39` | 估算单价（元/音频小时），不重算历史费用 |

两个正文开关默认都关闭，独立于 `log_requests`，不影响客户端收到的内容。只开启控制台显示时，Docker 或 systemd 仍可能保存控制台输出。
