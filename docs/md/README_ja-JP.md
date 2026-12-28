# DeepSeek ASR OpenAI Adapter

[![Version v0.1.0](https://img.shields.io/badge/version-v0.1.0-2563eb)](CHANGELOG_ja-JP.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-00ADD8?logo=go&logoColor=white)](../../go.mod)
[![Windows, Linux, Docker](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Docker-475569)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases)
[![Languages: EN, ZH, JA, KO, RU](https://img.shields.io/badge/languages-EN%20%7C%20ZH%20%7C%20JA%20%7C%20KO%20%7C%20RU-0f766e)](CONFIG_ja-JP.md)
[![GitHub Stars](https://img.shields.io/github/stars/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter?style=flat&logo=github&label=Stars&color=eab308)](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/stargazers)

[English](../../README.md) · [简体中文](README_zh-CN.md) · **日本語** · [한국어](README_ko-KR.md) · [Русский](README_ru-RU.md)

**ホーム** · [設定と API](CONFIG_ja-JP.md) · [処理の仕組み](DEVELOPMENT_ja-JP.md) · [変更履歴](CHANGELOG_ja-JP.md)

OpenAI Audio Transcriptions API 対応のアプリで [DeepSeek ASR](https://api-docs.deepseek.com/guides/asr/) を使えます。アダプターがローカルで音声を変換し、長い録音を分割します。DeepSeek のクラウドで文字起こしした結果を録音順にまとめて返します。

![アダプターのコンソール](../imgs/preview.png)

## インストール

[Release](https://github.com/SmallM1NG/DeepSeek-ASR-OpenAI-Adapter/releases/latest)

| ダウンロード | 環境 | 内容 |
| --- | --- | --- |
| `windows-amd64-with-ffmpeg-lite.zip` | [Windows AMD64](#windows) | 通常版に FFmpeg Lite を同梱 |
| `windows-amd64.zip` | [Windows AMD64](#windows) | 通常版、FFmpeg なし |
| `windows-arm64.zip` | [Windows ARM64](#windows) | 通常版、FFmpeg なし |
| `linux-amd64.zip` | [Linux AMD64](#linux) | systemd ユニット付き、FFmpeg なし |
| `linux-arm64.zip` | [Linux ARM64](#linux) | systemd ユニット付き、FFmpeg なし |
| `docker.zip` | [Docker](#docker)（AMD64 / ARM64） | Compose 設定付き、FFmpeg はビルド時に追加可能 |

[FFmpeg Lite](../../ci/ffmpeg/build.sh) は、FFmpeg 9.1 の機能を文字起こしに必要な音声処理に絞り、本プロジェクト用にビルドした軽量版です。

## 起動

パッケージを書き込み可能なフォルダーに展開します。起動ログに `[READY]` と表示されたら、[クライアントを接続](#クライアントの接続)できます。

### Windows

`deepseek-asr-openai-adapter.exe` をダブルクリックします。

### Linux

Debian / Ubuntu では `sudo apt install ca-certificates ffmpeg` で依存パッケージをインストールできます。

```sh
chmod +x deepseek-asr-openai-adapter
./deepseek-asr-openai-adapter
```

### Docker

Docker Compose v2 を使います。コンテナのユーザー（UID 10001）には `config.yaml` の読み取り権限が必要です。

```sh
docker compose build --build-arg WITH_FFMPEG=true adapter
docker compose up -d --no-build
```

`WITH_FFMPEG` を `false` にすると、FFmpeg なしでビルドできます。ログの確認には `docker compose logs -f adapter` を使います。

### ソースからの起動

Go 1.23 以上で、プロジェクトのルートから `go run . --config config.yaml` を実行します。ビルドのみなら `go build .` を使います。FFmpeg は別途用意してください。

Docker でビルドする場合は、ルートに `config.yaml` がなければ[設定例](../../config.example.yaml)をコピーして作成し、`deploy/docker` で上記の [Docker コマンド](#docker)を実行します。

## クライアントの接続

同じパソコンのアプリで OpenAI の文字起こしを選びます。

| 設定 | 入力する値 |
| --- | --- |
| Base URL | `http://127.0.0.1:8000/v1` |
| 文字起こしの完全な URL（必要な場合） | `http://127.0.0.1:8000/v1/audio/transcriptions` |
| Model | `deepseek-asr` |
| API Key（`passthrough`、既定） | 自分の [DeepSeek API キー](https://platform.deepseek.com/api_keys) |
| API Key（[`fixed`](CONFIG_ja-JP.md#認証)） | サーバー側で設定した `auth.adapter_key` の値 |

設定を保存したら、アプリでひと言録音し、文字起こしの結果が返ってくるか確認します。

接続できない場合は[稼働状況](http://127.0.0.1:8000/health)を確認してください。`{"status":"ok"}` は起動済みを示すだけで、キーの有効性は確認しません。

終了するには `Ctrl+C` を押します。Docker では `docker compose down` でデータボリュームを残して停止します。

[GPL-3.0-only](../../LICENSE) · [サードパーティのライセンスと著作権表示](../../THIRD-PARTY-LICENSES.txt)
