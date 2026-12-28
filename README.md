# DeepSeek ASR OpenAI Adapter

[![Version v0.1.0](https://img.shields.io/badge/version-v0.1.0-2563eb)](docs/md/CHANGELOG_en-US.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Windows, Linux, Docker](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Docker-475569)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases)
[![Languages: EN, ZH, JA, KO, RU](https://img.shields.io/badge/languages-EN%20%7C%20ZH%20%7C%20JA%20%7C%20KO%20%7C%20RU-0f766e)](docs/md/CONFIG_en-US.md)
[![GitHub Stars](https://img.shields.io/github/stars/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter?style=flat&logo=github&label=Stars&color=eab308)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/stargazers)

**English** · [简体中文](docs/md/README_zh-CN.md) · [日本語](docs/md/README_ja-JP.md) · [한국어](docs/md/README_ko-KR.md) · [Русский](docs/md/README_ru-RU.md)

**Home** · [Configuration & API](docs/md/CONFIG_en-US.md) · [How it works](docs/md/DEVELOPMENT_en-US.md) · [Changelog](docs/md/CHANGELOG_en-US.md)

Use [DeepSeek ASR](https://api-docs.deepseek.com/guides/asr/) with clients that support the OpenAI Audio Transcriptions API. The adapter converts audio and splits long recordings locally, sends the audio to DeepSeek for recognition, then returns the transcript in recording order.

![Adapter console](docs/imgs/preview.png)

## Installation

[Release](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases/latest)

| Download | Platform | Contents |
| --- | --- | --- |
| `windows-amd64-with-ffmpeg-lite.zip` | [Windows AMD64](#windows) | Standard adapter with FFmpeg Lite |
| `windows-amd64.zip` | [Windows AMD64](#windows) | Standard adapter without FFmpeg |
| `windows-arm64.zip` | [Windows ARM64](#windows) | Standard adapter without FFmpeg |
| `linux-amd64.zip` | [Linux AMD64](#linux) | Includes a systemd unit, no FFmpeg |
| `linux-arm64.zip` | [Linux ARM64](#linux) | Includes a systemd unit, no FFmpeg |
| `docker.zip` | [Docker](#docker) (AMD64 / ARM64) | Compose configuration, FFmpeg optional at build time |

We built [FFmpeg Lite](ci/ffmpeg/build.sh) from FFmpeg 9.1 specifically for this project, keeping only the audio features needed for transcription.

## Start the adapter

Extract the package to a writable folder. Once `[READY]` appears in the startup log, [connect your client](#connect-your-client).

### Windows

Double-click `deepseek-asr-openai-adapter.exe`.

### Linux

On Debian and Ubuntu, `sudo apt install ca-certificates ffmpeg` installs the dependencies.

```sh
chmod +x deepseek-asr-openai-adapter
./deepseek-asr-openai-adapter
```

### Docker

Use Docker Compose v2. The container user (UID 10001) needs read access to `config.yaml`.

```sh
docker compose build --build-arg WITH_FFMPEG=true adapter
docker compose up -d --no-build
```

Set `WITH_FFMPEG` to `false` to build without FFmpeg. To follow the logs, run `docker compose logs -f adapter`.

### Run from source

With Go 1.23+, run `go run . --config config.yaml` from the project root or compile with `go build .`. Install FFmpeg separately.

For a Docker build, copy the [template](config.example.yaml) to `config.yaml` in the project root if the file is missing. Run the [Docker commands](#docker) from `deploy/docker`.

## Connect your client

Select OpenAI audio transcription in a client on the same computer.

| Setting | Value |
| --- | --- |
| Base URL | `http://127.0.0.1:8000/v1` |
| Full transcription URL (if required) | `http://127.0.0.1:8000/v1/audio/transcriptions` |
| Model | `deepseek-asr` |
| API Key (`passthrough`, default) | Your [DeepSeek API key](https://platform.deepseek.com/api_keys) |
| API Key ([`fixed`](docs/md/CONFIG_en-US.md#choose-who-supplies-the-key)) | The value of `auth.adapter_key` on the server |

Save the settings, record a short phrase, and check that your client receives the transcript.

If the connection fails, check [service status](http://127.0.0.1:8000/health). `{"status":"ok"}` confirms the adapter is running, not that your key is valid.

Press `Ctrl+C` to stop the adapter. With Docker, `docker compose down` stops the service and keeps the data volume.

[GPL-3.0-only](LICENSE) · [Third-party licenses and notices](THIRD-PARTY-LICENSES.txt)
