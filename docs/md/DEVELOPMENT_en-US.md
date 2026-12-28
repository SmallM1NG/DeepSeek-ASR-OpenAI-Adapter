# DeepSeek ASR OpenAI Adapter

**English** · [简体中文](DEVELOPMENT_zh-CN.md) · [日本語](DEVELOPMENT_ja-JP.md) · [한국어](DEVELOPMENT_ko-KR.md) · [Русский](DEVELOPMENT_ru-RU.md)

[Home](../../README.md) · [Configuration & API](CONFIG_en-US.md) · **How it works** · [Changelog](CHANGELOG_en-US.md)

## From one upload to one transcript

The client uploads a recording to the adapter using the OpenAI transcription API format. The adapter checks the audio locally, splits it if needed, and sends each chunk to [DeepSeek ASR](https://api-docs.deepseek.com/guides/asr/) for recognition. Once all chunks succeed, the adapter joins the text in recording order and returns the full transcript in one response. No audio goes to OpenAI.

### Accept the client request

At [startup](../../internal/app/app.go), the adapter loads its configuration, opens the listening port, and checks the temporary directory and audio decoders. In `fixed` mode, it checks the key and balance in the background by default. The local service starts even if that check fails.

The client sends `POST /v1/audio/transcriptions` to the adapter. In `passthrough` mode (the default), the [handler](../../internal/openai/handler.go) checks the Bearer token’s format and uses the client’s DeepSeek key. In `fixed` mode, it checks the token against `adapter_key` and uses the server’s DeepSeek key for recognition.

By default, two requests can run at once. When both slots are busy, up to eight more transcription requests can [wait in arrival order](../../internal/openai/queue.go). If the queue is full or the wait reaches 30 seconds, the adapter returns HTTP `429` before reading the recording.

The handler leaves queued request bodies unread. If an HTTP/1.1 client disconnects while waiting, its queue entry may remain until a slot opens or the wait expires. Set `max_queued_requests: 0` to disable queueing.

Once a slot opens, the adapter reads the `multipart/form-data` body and saves the contents of `file` to a local temporary file. It checks that `model` is `deepseek-asr` and validates `response_format` if the client supplied it. Recognition starts only after the adapter reads the entire HTTP body. If the upload times out and the connection still allows a reply, the adapter returns HTTP `408`.

### Check and split the recording locally

With the default settings, the adapter reads 16 kHz mono PCM16 WAV directly. For formats such as MP3 and M4A, FFmpeg extracts the audio track and converts it to the same PCM format. The default limits for the whole upload are 200 MiB and 60 minutes. **Each chunk** sent to DeepSeek must fit within 8 MiB and 120 seconds.

If the remaining audio fits in one chunk, the adapter keeps it intact. Otherwise it [looks for a pause](../../internal/audio/audio.go) to avoid cutting through speech. By default, it compares 100 ms windows between seconds 100 and 115 of the current chunk and cuts at the midpoint of the quietest window. Ties favor the last window. The next chunk starts at the cut, with no overlap or discarded silence.

Suppose a 121-second recording contains a phrase at the start, a phrase at the end, and silence in between. All the windows in the search range are silent. The last spans 114.90 to 115.00 seconds, so the cut falls at **114.95 seconds**.

The adapter keeps a single prepared chunk in memory. For multiple chunks, it [uses a temporary file](../../internal/audio/batch.go) and reads each chunk by number before sending it. It checks the entire recording and prepares all chunks before sending any audio to DeepSeek. If decoding fails near the end or the recording exceeds the duration limit, even the first chunk stays local.

### Send chunks to DeepSeek in parallel

The adapter builds a [new request](../../internal/deepseek/client.go) to DeepSeek’s `POST /v1/tools/asr` for each chunk. The form contains only `file`, named `audio.wav` by default or `audio.ogg` for [Ogg Opus](CONFIG_en-US.md#audio-sent-to-deepseek). The original filename, `model`, and `response_format` stay local.

The two slots above count client requests. A separate [limit on ASR calls](../../internal/transcription/transcription.go) allows up to five chunks in flight **across all recordings** by default. If a slot is free, the adapter can send chunk 2 without waiting for chunk 1 to finish.

### Assemble the transcript in recording order

Parallel requests can finish out of order. Suppose DeepSeek returns the result for chunk 2 first:

| Chunk (in response order) | Position in the recording | `text` from DeepSeek |
| --- | --- | --- |
| 2 | 114.95 to 121 s | Recording stopped. |
| 1 | 0 to 114.95 s | Recording started. |

The adapter stores each result by chunk number. Once both succeed, it appends the text of chunk 2 to that of chunk 1. The default JSON response is:

```json
{"text":"Recording started. Recording stopped."}
```

With `response_format=text`, the client gets just the value of `text`. Both formats return the full transcript in one response.

![One client upload passes through local authentication, queuing and audio preparation. DeepSeek recognizes each chunk, and the adapter joins the results in recording order.](../imgs/transcription.svg)

## If a chunk fails

Suppose chunk 2 succeeds but DeepSeek returns `503` for chunk 1. The adapter keeps the result for chunk 2 and resends only chunk 1. Only `429` and `503` from DeepSeek trigger retries. By default the adapter retries twice at most, waiting 0.5 seconds before the first retry and 1 second before the second. Other chunks can use the slot during each wait.

If chunk 1 ultimately fails, the adapter cancels outstanding work for that recording and returns an error without a partial transcript. It cleans up the upload and temporary chunks whether the request succeeds or fails.

## Estimate the cost

The adapter [estimates usage](../../internal/usage/session.go) from `duration_ms` for each successful chunk, falling back to the local duration if the value is missing or invalid. It rounds each chunk up to a whole second, so 114.95 and 6.05 seconds count as **115 + 7 = 122 seconds**. DeepSeek may charge for successful chunks even if the request as a whole fails. Check your DeepSeek bill for the actual amount.
