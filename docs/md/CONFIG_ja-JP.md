# DeepSeek ASR OpenAI Adapter

[English](CONFIG_en-US.md) · [简体中文](CONFIG_zh-CN.md) · **日本語** · [한국어](CONFIG_ko-KR.md) · [Русский](CONFIG_ru-RU.md)

[ホーム](README_ja-JP.md) · **設定と API** · [処理の仕組み](DEVELOPMENT_ja-JP.md) · [変更履歴](CHANGELOG_ja-JP.md)

## HTTP API

`/health` 以外のリクエストには `Authorization: Bearer <キー>` を付けます。アプリで文字起こしを試すには、[クライアントの接続](README_ja-JP.md#クライアントの接続)をご覧ください。

| リクエスト | 用途 |
| --- | --- |
| `POST /v1/audio/transcriptions` | `multipart/form-data` で `model=deepseek-asr` と `file` 1 件を送信 |
| `GET /v1/models` | モデル一覧を取得 |
| `GET /v1/key/check` | 音声を送らずに DeepSeek でキーと残高を確認 |
| `GET /health` | キーなしでローカルサービスの稼働を確認 |

`response_format` の既定値は `json` です。本文だけなら `text` を指定します。ストリーミング、タイムスタンプ、字幕には対応していません。言語は DeepSeek が自動判定し、アダプターは `language`、`prompt`、`temperature` を転送しません。

## 認証

既定の `passthrough` では、設定ファイルのキーを両方とも空欄にします。`fixed` では異なる 2 つのキーを設定し、クライアントには `adapter_key` だけを渡します。キーは空白を除く表示可能な ASCII 文字で 1～4096 文字です。

```yaml
auth:
  mode: fixed
  adapter_key: "REPLACE_WITH_RANDOM_LOCAL_TOKEN"
  deepseek_api_key: "REPLACE_WITH_DEEPSEEK_KEY"
  check_on_start: true
```

## 設定ファイルを変更する

`--config` がなければ、本体の隣、作業ディレクトリの順に `config.yaml` を探します。相対パスは[設定ファイル](../../config.example.yaml)のあるフォルダーが基準です。日本語表示にするには `language` を `ja-JP` に変更して再起動します。

`#` で始まる行は、その下の設定項目の説明です。行頭の空白を変えずにコロンの右側の値を編集し、保存してから再起動してください。

停止中に `--check` を付けると、設定、ポート、デコーダーをオフラインで確認できます。`--check-key` はオンラインでキーと残高を確認します。Docker では変更後に `docker compose up -d --force-recreate` を実行します。Linux での自動起動には [systemd の設定例](../../deploy/linux/deepseek-asr-openai-adapter.service)を参照してください。

### 表示と保存先

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `language` | `en-US` | `en-US`、`zh-CN`、`ja-JP`、`ko-KR`、`ru-RU`。端末、ログ、エラーの表示言語 |
| `data_dir` | `data` | ログと統計の保存先。空欄不可。統計の上書きを防ぐため、インスタンスごとに別のフォルダーを使用。Compose で単一のインスタンスを実行する場合は既定値を推奨 |
| `temp_dir` | `""` | 受信ファイルと分割音声の一時保存先。空欄なら OS の一時ディレクトリ |
| `cleanup_stale_temp` | `true` | 起動時と `--check` 時に、異常終了後に残った未使用の専用作業領域を削除 |
| `log_to_file` | `true` | `data_dir/logs/` に日別ログを保存 |
| `log_retention_days` | `7` | 当日を含む 1～3650 日。起動時と日付が変わって最初の書き込み時に古いログを削除 |

### 接続と認証

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `listen` | `"127.0.0.1:8000"` | `ホスト:ポート`。ポートは 1～65535。起動引数 `--listen` が優先 |
| `auth.mode` | `passthrough` | `passthrough` は各自のキー、`fixed` はアダプター側の固定キーを使用 |
| `auth.adapter_key` | `""` | `fixed` でクライアントに渡すキー。`passthrough` では空欄 |
| `auth.deepseek_api_key` | `""` | `fixed` で DeepSeek に送るキー。`passthrough` では空欄 |
| `auth.check_on_start` | `true` | `fixed` の起動時にキーと残高の利用可否を確認。失敗時は警告を出して起動を続行 |

### ローカル音声入力

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `ffmpeg_path` | `""` | バージョン番号ではなく、FFmpeg の実行ファイルか、そのフォルダーのパスを指定します。空欄なら自動検出します。 |
| `audio_track_index` | `0` | 0～2147483647。音声トラックだけを 0 から数えます。2 本目以降は FFmpeg が必要 |
| `passthrough_ogg_opus` | `false` | 条件に合う Ogg Opus を元のタグも含めて変換せずに送信 |

直接送信は先頭トラックの単一ストリーム（1～2 チャンネル）で 1 区間に収まる場合のみ。ステレオは左チャンネルだけを認識します。

同梱の FFmpeg Lite を使う場合は `ffmpeg_path` を空欄にします。パスを指定する場合は、次の例に従ってこの行を書き換えます。行頭に空白を入れず、Windows のパスはシングルクォートで囲んでください。

| 指定方法 | 設定例（1 行だけ選択） |
| --- | --- |
| 自動検出 | `ffmpeg_path: ""` |
| Windows の実行ファイル | `ffmpeg_path: 'D:\FFmpeg\bin\ffmpeg.exe'` |
| Windows のフォルダー | `ffmpeg_path: 'D:\FFmpeg\bin'` |
| Linux の実行ファイル | `ffmpeg_path: '/usr/bin/ffmpeg'` |

指定先、本体のフォルダー、`PATH` の順に検索します。Windows では各フォルダーで `ffmpeg.exe` を先に試し、使えなければ `ffmpeg-lite.exe` を試します。

### DeepSeek に送信する音声

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `upstream_audio_format` | `wav` | 変換後の形式。`wav` はモノラル PCM16、`ogg_opus` はモノラルの非可逆圧縮。後者には `libopus` 対応の FFmpeg が必要 |
| `wav_sample_rate_hz` | `16000` | WAV 出力用。8000、16000、22050、24000、32000、44100、48000 Hz |
| `opus_bitrate_kbps` | `32` | Opus 出力用。1～256 kbps。可変ビットレートでは目標値 |
| `opus_vbr` | `false` | Opus のビットレートを `false` で固定、`true` で可変に設定 |

### 録音の上限と分割

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `max_upload_mb` | `200` | 変換前のファイル 1 件の上限。1 MiB 以上 |
| `max_duration_seconds` | `3600` | 録音全体の長さの上限。1 秒以上、既定は 1 時間。直接送信にも適用 |
| `chunk_seconds` | `120` | 1 区間の上限。1～120 秒。1 区間あたり 8 MiB の制限も適用 |
| `silence_search_start_seconds` | `20` | 0～120 秒。区間の上限から何秒前に静かな箇所を探し始めるか |
| `silence_search_end_seconds` | `5` | 0～120 秒。区間の上限から何秒前に探索を終えるか |
| `preprocess_timeout_seconds` | `180` | 1～86400 秒。デコード、分割、エンコードの制限時間 |
| `processing_timeout_seconds` | `1200` | 1～86400 秒。受信完了後の前処理、認識、再試行を含む総時間 |

探索開始値は終了値より大きくします。両方が `0` の場合や、開始値が 1 区間の実際の上限以上の場合は、静かな箇所を探さずに上限で分割します。例えば `chunk_seconds` だけを `6` にすると、60 秒の録音は 10 区間に分かれます。

### 同時処理と再試行

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `max_concurrent_requests` | `2` | 1 以上。文字起こしとキー確認が共有するローカルの同時処理数 |
| `max_queued_requests` | `8` | 0 以上。空きを待てる文字起こしの件数。`0` は待機なし |
| `queue_timeout_seconds` | `30` | 1～1200 秒。処理開始までの待ち時間の上限 |
| `max_parallel_chunks` | `5` | 1～50。全録音を合わせた同時送信数。アカウントの上限 50 件はほかのアプリと共有 |
| `upstream_timeout_seconds` | `120` | 1～1200 秒。1 回の送信開始から応答の受信完了まで。アップロード自体は最長 10 分 |
| `max_retries` | `2` | 0 以上。DeepSeek が HTTP 429 または 503 を返した区間の追加試行回数。`0` で無効 |

### ログ、利用統計、料金

| 項目 | 既定値 | 指定できる値と用途 |
| --- | --- | --- |
| `log_requests` | `true` | 利用量を集計し、リクエストごとにファイル形式、サイズ、前処理と認識の所要時間を記録。`log_to_file` が有効なら日別ログにも保存 |
| `show_transcription` | `false` | 文字起こし結果の全文をコンソールに表示 |
| `log_transcription` | `false` | 文字起こし結果の全文を日別ログに保存。`log_to_file: true` が必要 |
| `persist_stats` | `true` | `log_requests` が有効なとき、累計を `data_dir/stats.json` に保存。`version` は最後に書き込んだアダプターのバージョンで、`vX.Y.Z` 形式の文字列のみ有効 |
| `price_cny_per_hour` | `0.39` | 0 以上の有限値。音声 1 時間あたりの人民元単価。概算用で自動更新なし |

文字起こし結果の出力はどちらも既定で無効で、`log_requests` とは別に設定できます。設定を変えてもクライアントへの応答は変わりません。コンソール表示だけを有効にした場合でも、Docker や systemd が出力を保存することがあります。
