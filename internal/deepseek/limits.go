package deepseek

import "time"

// https://api-docs.deepseek.com/guides/asr/ (per ASR file, not per local upload).
// The concurrency quota belongs to the account, including other applications.
const (
	ASRMaxBytes      = 8 << 20
	ASRMaxSeconds    = 120
	ASRUploadTimeout = 10 * time.Minute
	ASRMaxConcurrent = 50
)
