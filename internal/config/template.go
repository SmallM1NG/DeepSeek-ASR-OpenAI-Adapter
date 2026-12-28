package config

import (
	"bytes"
	"fmt"
	"strings"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
	"go.yaml.in/yaml/v3"
)

// Generate the example and first-run file from the same safe defaults. Keep
// help above the settings so the editable lines contain only YAML values.
func defaultYAML() ([]byte, error) {
	var doc yaml.Node
	if err := doc.Encode(defaults()); err != nil {
		return nil, err
	}
	sections := map[string]i18n.Message{
		"language":                i18n.SectionRuntime,
		"listen":                  i18n.SectionAccess,
		"ffmpeg_path":             i18n.SectionAudio,
		"upstream_audio_format":   i18n.SectionEncoding,
		"max_upload_mb":           i18n.SectionLimits,
		"max_concurrent_requests": i18n.SectionRequests,
		"log_requests":            i18n.SectionUsage,
	}
	help := map[string]string{
		"language":           "Display language only: en-US, zh-CN, ja-JP, ko-KR, ru-RU.",
		"data_dir":           "Logs and usage totals. Keep the default for the Docker volume.",
		"temp_dir":           "Temporary audio files. Leave blank to use the system temp folder.",
		"cleanup_stale_temp": "Remove abandoned adapter workspaces at startup.",
		"log_to_file":        "Write daily logs to data_dir/logs/.",
		"log_retention_days": "Days of logs to keep, including today (1-3650).",

		"listen":           "Address and port. The default allows connections from this computer only.",
		"mode":             "passthrough: clients supply their own DeepSeek keys. Leave both keys blank.\nfixed: set two different keys below.",
		"adapter_key":      "Fixed mode: give this access key to your clients.",
		"deepseek_api_key": "Fixed mode: keep this DeepSeek API key on the server.",
		"check_on_start":   "Fixed mode: check the key and available balance at startup.",

		"ffmpeg_path": `Leave blank for auto-detection (adapter folder, then PATH), including Lite.
Enter the path to the FFmpeg executable or its folder, not a version number.
Windows file:   'D:\FFmpeg\bin\ffmpeg.exe'
Windows folder: 'D:\FFmpeg\bin'
Linux file:     '/usr/bin/ffmpeg'`,
		"audio_track_index":    "Audio track, not channel. 0 is the first track. Others require FFmpeg.",
		"passthrough_ogg_opus": "Send eligible Ogg Opus files unchanged, including tags.\nFor stereo files sent this way, DeepSeek uses only the left channel.",

		"upstream_audio_format": "wav (mono PCM16) or ogg_opus (lossy, requires FFmpeg with libopus).",
		"wav_sample_rate_hz":    "WAV only. Sample rate in Hz: " + wavRates + ".",
		"opus_bitrate_kbps":     fmt.Sprintf("Opus only. Bitrate in kbps (%d-%d). With VBR this is the target rate.", audio.MinOpusKbps, audio.MaxOpusKbps),
		"opus_vbr":              "Opus only. false: constant bitrate. true: variable bitrate.",

		"max_upload_mb":                "Maximum size of the original upload in MiB, before conversion.",
		"max_duration_seconds":         "Maximum length of the whole recording in seconds.",
		"chunk_seconds":                fmt.Sprintf("Seconds per chunk (1-%d). Each chunk must also fit within %d MiB.", deepseek.ASRMaxSeconds, deepseek.ASRMaxBytes>>20),
		"silence_search_start_seconds": "Start looking for a quiet cut this many seconds before the chunk limit.\nUse a larger value than the end offset, or set both to 0 for exact cuts.",
		"silence_search_end_seconds":   "Stop looking this many seconds before the same limit.",
		"preprocess_timeout_seconds":   "Time to decode, split and encode the recording (1-86400 seconds).",
		"processing_timeout_seconds":   "Total time after upload, including preparation and retries (1-86400 seconds).",

		"max_concurrent_requests":  "Active transcriptions and key checks combined.",
		"max_queued_requests":      "Waiting transcriptions. Set to 0 to reject new requests when busy.",
		"queue_timeout_seconds":    "Time to wait for a free slot (1-1200 seconds).",
		"max_parallel_chunks":      fmt.Sprintf("Parallel chunks for this instance (1-%d). All clients share the account limit.", deepseek.ASRMaxConcurrent),
		"upstream_timeout_seconds": "Time per attempt, including upload and response (1-1200 seconds).",
		"max_retries":              "Extra attempts for HTTP 429 and 503 only. Set to 0 to disable retries.",

		"log_requests":       "Log request details and track usage. Transcript output is independent.",
		"show_transcription": "Print the final transcript to the console.",
		"log_transcription":  "Save the final transcript in the daily log. Requires log_to_file: true.",
		"persist_stats":      "Save totals to data_dir/stats.json when request logging is on.",
		"price_cny_per_hour": "Estimated cost in CNY per hour of audio. This does not affect billing.",
	}
	var annotate func(*yaml.Node)
	annotate = func(mapping *yaml.Node) {
		for i := 0; i < len(mapping.Content); i += 2 {
			key, value := mapping.Content[i], mapping.Content[i+1]
			if i > 0 {
				key.HeadComment = "\n"
			}
			if id, ok := sections[key.Value]; ok {
				heading := "# ======== " + i18n.English.Text(id) + " "
				key.HeadComment += heading + strings.Repeat("=", max(0, 68-len(heading))) + "\n\n"
			}
			if value.Kind == yaml.MappingNode {
				annotate(value)
			} else {
				key.HeadComment += "# " + strings.ReplaceAll(help[key.Value], "\n", "\n# ")
			}
		}
	}
	annotate(&doc)
	var buf bytes.Buffer
	buf.WriteString("# " + identity.Name + "\n# Save as config.yaml and restart the adapter after changes.\n# Relative paths start in the folder containing this file.\n\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	// yaml.v3 indents the blank lines between nested auth settings.
	return bytes.ReplaceAll(buf.Bytes(), []byte("\n  \n"), []byte("\n\n")), nil
}
