# DeepSeek ASR OpenAI Adapter

**English** · [简体中文](CONFIG_zh-CN.md) · [日本語](CONFIG_ja-JP.md) · [한국어](CONFIG_ko-KR.md) · [Русский](CONFIG_ru-RU.md)

[Home](../../README.md) · **Configuration & API** · [How it works](DEVELOPMENT_en-US.md) · [Changelog](CHANGELOG_en-US.md)

## HTTP API

Send `Authorization: Bearer <key>` on every request except `/health`. To try a recording in your app, see [Connect your client](../../README.md#connect-your-client).

| Request | Purpose |
| --- | --- |
| `POST /v1/audio/transcriptions` | Send `model=deepseek-asr` and one `file` as `multipart/form-data`. |
| `GET /v1/models` | List available models. |
| `GET /v1/key/check` | Check the key and balance with DeepSeek without sending audio. |
| `GET /health` | Check the local service without a key. |

`response_format` defaults to `json`. Set it to `text` for plain text. The adapter does not support streaming, timestamps or subtitles. DeepSeek detects the language. The adapter ignores `language`, `prompt` and `temperature`.

## Choose who supplies the key

Leave both keys blank for `passthrough`. For `fixed`, replace both placeholders and share only `adapter_key` with clients:

```yaml
auth:
  mode: fixed
  adapter_key: "REPLACE-WITH-A-RANDOM-LOCAL-TOKEN"
  deepseek_api_key: "REPLACE-WITH-YOUR-DEEPSEEK-KEY"
  check_on_start: true
```

Use distinct literal keys (1–4096 visible ASCII characters, no spaces). Keep the file private. For remote access, use an authenticated HTTPS proxy.

## Edit the configuration

The adapter looks for `config.yaml` beside the executable, then in the working directory. Use `--config PATH` to override. Relative paths start at the configuration directory.

Use the [template](../../config.example.yaml) or `{}` for defaults. Lines starting with `#` explain the setting below. Keep the indentation, change the value after the colon and restart the adapter.

With the service stopped, use `--check` to check the configuration, port and decoder offline. Use `--check-key` for an online key and balance check.

For Compose, run `docker compose up -d --force-recreate` after edits. To run on Linux at boot, see the [sample systemd unit](../../deploy/linux/deepseek-asr-openai-adapter.service).

### Program and files

| Setting | Default | Values and effect |
| --- | --- | --- |
| `language` | `en-US` | Messages only: `en-US`, `zh-CN`, `ja-JP`, `ko-KR`, `ru-RU`. |
| `data_dir` | `data` | Nonblank writable directory for logs and totals. Use a separate one per instance. |
| `temp_dir` | `""` | Trusted writable directory for uploads and chunks. Empty uses system temp. |
| `cleanup_stale_temp` | `true` | On Windows and Linux, remove abandoned adapter workspaces at startup and during `--check`. |
| `log_to_file` | `true` | Write daily logs to `data_dir/logs/`. |
| `log_retention_days` | `7` | 1–3650 local calendar days including today. Cleanup runs at startup and on the first write of a new day. |

### Network and authentication

| Setting | Default | Values and effect |
| --- | --- | --- |
| `listen` | `127.0.0.1:8000` | `host:port`, port 1–65535. `--listen` overrides it for one run. Compose sets the container address separately. |
| `auth.mode` | `passthrough` | `passthrough` uses the client’s DeepSeek key. `fixed` uses the server’s key. |
| `auth.adapter_key` | `""` | Local client token. Required only in fixed mode, otherwise empty. |
| `auth.deepseek_api_key` | `""` | Server’s DeepSeek credential. Required only in fixed mode, otherwise empty. |
| `auth.check_on_start` | `true` | In fixed mode, check balance availability in the background. Failure warns but doesn’t stop the server. |

### Local audio input

| Setting | Default | Values and effect |
| --- | --- | --- |
| `ffmpeg_path` | `""` | Path to the FFmpeg executable or its directory, not a version number. Leave blank for automatic detection. |
| `audio_track_index` | `0` | 0–2147483647. Count audio tracks from zero, not channels. Later tracks need FFmpeg. |
| `passthrough_ogg_opus` | `false` | Send eligible Ogg Opus unchanged, including tags. For stereo, DeepSeek reads only the left channel. |

Leave `ffmpeg_path` blank to use the bundled FFmpeg Lite. To specify a path, use one of the examples below without indentation. Use single quotes around Windows paths to preserve backslashes.

| Use case | Configuration (choose one line) |
| --- | --- |
| Automatic detection | `ffmpeg_path: ""` |
| Windows executable | `ffmpeg_path: 'D:\FFmpeg\bin\ffmpeg.exe'` |
| Windows directory | `ffmpeg_path: 'D:\FFmpeg\bin'` |
| Linux executable | `ffmpeg_path: '/usr/bin/ffmpeg'` |

The adapter tries the configured path first, then its own directory, then `PATH`. In each Windows directory, it tries `ffmpeg.exe` before `ffmpeg-lite.exe`.

### Audio sent to DeepSeek

| Setting | Default | Values and effect |
| --- | --- | --- |
| `upstream_audio_format` | `wav` | `wav` sends mono PCM16. `ogg_opus` uses lossy compression and requires FFmpeg with `libopus`. |
| `wav_sample_rate_hz` | `16000` | WAV only: 8000, 16000, 22050, 24000, 32000, 44100 or 48000 Hz. |
| `opus_bitrate_kbps` | `32` | 1–256 kbps for Opus. Target rate when VBR is on. |
| `opus_vbr` | `false` | Use variable instead of constant Opus bitrate when enabled. |

### Recording limits and splitting

| Setting | Default | Values and effect |
| --- | --- | --- |
| `max_upload_mb` | `200` | Maximum size of one original file before conversion, in MiB. Minimum 1. |
| `max_duration_seconds` | `3600` | Maximum length of the whole recording, including passthrough. Minimum 1 second, default 1 hour. |
| `chunk_seconds` | `120` | 1–120 seconds per chunk. The 8 MiB file limit can shorten it. |
| `silence_search_start_seconds` | `20` | 0–120 seconds before the effective chunk limit. Must exceed the end offset unless both are zero. |
| `silence_search_end_seconds` | `5` | 0–120 seconds before that limit. Set both offsets to zero to cut at the limit. |
| `preprocess_timeout_seconds` | `180` | 1–86400 seconds to decode, split and encode, within the whole-file deadline. |
| `processing_timeout_seconds` | `1200` | 1–86400 seconds after upload for preparation, recognition and retries. |

If the start offset equals or exceeds the effective chunk limit, the adapter cuts at that limit without searching for silence. For example, changing only `chunk_seconds` to `6` splits a 60-second recording into 10 chunks.

### Concurrency and retries

| Setting | Default | Values and effect |
| --- | --- | --- |
| `max_concurrent_requests` | `2` | At least 1. Active transcriptions and HTTP key checks combined. |
| `max_queued_requests` | `8` | At least 0. Waiting transcriptions. `0` rejects immediately when busy. Key checks never queue. |
| `queue_timeout_seconds` | `30` | 1–1200 seconds to wait for a local slot. |
| `max_parallel_chunks` | `5` | 1–50 upstream calls across this process. All clients share the account’s 50-call limit. |
| `upstream_timeout_seconds` | `120` | 1–1200 seconds per attempt including upload and response. DeepSeek allows at most 10 minutes for upload. |
| `max_retries` | `2` | At least 0. Extra attempts per chunk for upstream 429 or 503 only. `0` disables retries. |

### Logs, usage and cost

| Setting | Default | Values and effect |
| --- | --- | --- |
| `log_requests` | `true` | Track usage and log each request’s file format, size, and preprocessing and recognition times. With `log_to_file` enabled, the daily log includes the same details. |
| `show_transcription` | `false` | Print the final transcript to the console. |
| `log_transcription` | `false` | Save the final transcript in the daily log. Requires `log_to_file: true`. |
| `persist_stats` | `true` | Save totals to `data_dir/stats.json` when `log_requests` is on. `version` identifies the adapter that last wrote the file and must be a string in `vX.Y.Z` format. |
| `price_cny_per_hour` | `0.39` | Finite, nonnegative CNY per audio hour. For [estimates](DEVELOPMENT_en-US.md#estimate-the-cost) only. |

Both transcript settings default to `false` and work independently of `log_requests`. Neither changes the response sent to the client. Docker or systemd may retain console output even when you enable only `show_transcription`.
