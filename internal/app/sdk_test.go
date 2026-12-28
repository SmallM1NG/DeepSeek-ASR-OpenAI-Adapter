//go:build sdk

package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/audio"
	"deepseek-asr-openai-adapter/internal/config"
	"deepseek-asr-openai-adapter/internal/deepseek"
	"deepseek-asr-openai-adapter/internal/ffmpeg"
	"deepseek-asr-openai-adapter/internal/scratch"
)

// Exercise the production handler, decoder, scheduler and DeepSeek client.
// Never send credentials or test audio over the network to the actual provider.
type fakeASR struct {
	calls     atomic.Int32
	format    audio.Format
	wavRate   int
	mu        sync.Mutex
	firstOpus []byte
}

func (f *fakeASR) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	if req.URL.String() != "https://api.deepseek.com/v1/tools/asr" || req.Header.Get("Authorization") != "Bearer test-upstream" {
		return nil, errors.New("unexpected upstream target or credentials")
	}
	reader, err := req.MultipartReader()
	if err != nil {
		return nil, err
	}
	part, err := reader.NextPart()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(part)
	if err != nil || part.FormName() != "file" || len(data) <= 44 || len(data) > deepseek.ASRMaxBytes {
		return nil, errors.New("invalid audio chunk")
	}
	f.calls.Add(1)
	long := len(data)-44 > 60*f.wavRate*2
	if f.format == audio.OggOpus {
		if part.FileName() != "audio.ogg" || part.Header.Get("Content-Type") != "audio/ogg" || !bytes.HasPrefix(data, []byte("OggS")) || !bytes.Contains(data, []byte("OpusHead")) {
			return nil, errors.New("invalid Ogg Opus upload")
		}
		long = len(data) > 100*6000 // 48 kbps CBR, not the 32 kbps default
		if long {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.firstOpus == nil {
				f.firstOpus = data
				return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
			}
			if !bytes.Equal(f.firstOpus, data) {
				return nil, errors.New("retry did not reuse Ogg bytes")
			}
		}
	} else if part.FileName() != "audio.wav" || part.Header.Get("Content-Type") != "audio/wav" || !bytes.HasPrefix(data, []byte("RIFF")) ||
		int(binary.LittleEndian.Uint32(data[24:])) != f.wavRate || len(data)-44 > 120*f.wavRate*2 {
		return nil, errors.New("invalid WAV upload")
	}
	text := `{"text":"短片段。"}`
	if long {
		text = `{"text":"长片段。"}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text))}, nil
}

func TestOpenAIPython(t *testing.T) {
	t.Run("wav", func(t *testing.T) { testSDKFormat(t, audio.WAV, 16000) })
	t.Run("wav_48k", func(t *testing.T) { testSDKFormat(t, audio.WAV, 48000) })
	t.Run("ogg_opus", func(t *testing.T) { testSDKFormat(t, audio.OggOpus, 48000) })
}

func testSDKFormat(t *testing.T, format audio.Format, wavRate int) {
	terminal := captureLogs(t) // Match the logger flags used by the real CLI.
	cfg, err := config.Load(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.Auth = config.Auth{Mode: "fixed", AdapterKey: "test-local", DeepSeekAPIKey: "test-upstream"}
	rate := "16000"
	decoder, err := ffmpeg.Resolve(context.Background(), cfg.FFmpegPath, cfg.Language)
	if err == nil {
		rate = "8000" // force a real FFmpeg resample for the first request
		t.Log("FFmpeg", cfg.Language.Text(decoder.Source), decoder.Version)
	} else if wavRate != 16000 {
		t.Skip("requires FFmpeg for resampling or Opus")
	}
	cfg.FFmpegPath = decoder.Path
	cfg.UpstreamAudioFormat = format
	cfg.WAVSampleRateHz = config.Integer(wavRate)
	wantCalls := int32(3)
	if format == audio.OggOpus {
		cfg.OpusBitrateKbps = 48
		if cfg.AudioOutput().Opus.Check(context.Background()) != nil {
			t.Skip("requires FFmpeg with libopus")
		}
		wantCalls++ // one simulated rejection of the long chunk
	}
	transport := &fakeASR{format: format, wavRate: wavRate}
	old := http.DefaultTransport
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = old }()
	cfg.DataDir = t.TempDir()
	workspace, err := scratch.Open(filepath.Join(t.TempDir(), "音频 scratch"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	cfg.TempDir = workspace.Dir
	cfg.LogTranscription = true
	startup, finish := startLogging(cfg, "test-config", false, true)
	server := httptest.NewServer(startup.newHandler(cfg, startup.startUsage(cfg)))
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python", "-X", "utf8", "-c", `
import io, sys, wave
import httpx, openai

def wav(seconds, rate=16000):
    buf = io.BytesIO()
    with wave.open(buf, 'wb') as stream:
        stream.setparams((1, 2, rate, 0, 'NONE', ''))
        stream.writeframes(bytes(rate * 2 * seconds))
    return ('recording.wav', buf.getvalue(), 'audio/wav')

with openai.OpenAI(base_url=sys.argv[1] + '/v1', api_key='test-local', max_retries=0,
                   http_client=httpx.Client(trust_env=False, timeout=10)) as client:
    assert [m.id for m in client.models.list()] == ['deepseek-asr']
    transcribe = client.audio.transcriptions.create
    assert transcribe(model='deepseek-asr', file=wav(1, int(sys.argv[2])), language='zh').text == '短片段。'
    assert transcribe(model='deepseek-asr', file=wav(121), response_format='text') == '长片段。短片段。'
    try:
        transcribe(model='deepseek-asr', file=wav(1), response_format='srt')
    except openai.BadRequestError as exc:
        assert exc.param == 'response_format'
    else:
        raise AssertionError('unsupported format accepted')
print('OpenAI Python SDK', openai.__version__)
`, server.URL, rate)
	output, err := cmd.CombinedOutput()
	server.Close() // Wait for the final request's log batch before reading it.
	finish(nil)
	for _, pattern := range []string{"upload-*", "asr-chunks-*"} {
		files, err := filepath.Glob(filepath.Join(workspace.Dir, pattern))
		if err != nil || len(files) != 0 {
			t.Fatalf("request left temporary audio: %v %v", files, err)
		}
	}
	if err := workspace.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(workspace.Dir); !os.IsNotExist(err) {
		t.Fatal("workspace was not removed")
	}
	if err != nil || transport.calls.Load() != wantCalls {
		t.Fatalf("SDK test: %v; %d ASR calls\n%s", err, transport.calls.Load(), output)
	}
	report := terminal.String()
	daily := dailyLogText(t, cfg.DataDir)
	if strings.Count(daily, "  Transcript  ") != 2 || !strings.Contains(daily, "[#0001]  Transcript  短片段。") ||
		!strings.Contains(daily, "[#0002]  Transcript  长片段。短片段。") {
		t.Error("expected one ordered transcript per successful request, not per chunk or retry")
	}
	stats, err := os.ReadFile(filepath.Join(cfg.DataDir, "stats.json"))
	if err != nil || bytes.Contains(stats, []byte("片段")) {
		t.Fatalf("expected aggregate statistics without transcripts: %v", err)
	}
	for _, private := range []string{"test-local", "test-upstream", "recording.wav", "长片段", "短片段"} {
		if strings.Contains(report, private) {
			t.Fatal("request contents appeared in the SDK log")
		}
	}
	for _, want := range []string{
		"[#0001]  Received    POST /v1/audio/transcriptions", "[#0001]  Uploaded    WAV",
		"[#0001]  Prepared    1.000 s", "[#0001]  Recognized  1.000 s",
		"[#0002]  Chunk done  1/2", "[#0002]  Chunk done  2/2",
		"[#0002]  This call   audio 121.000 s → 122 s billable", "[#0003]  Failed      HTTP 400 unsupported_value",
		"[#0003]  Reason", "[STATS]  All time    2 OK / 1 failed",
	} {
		if strings.Count(report, want) != 1 || strings.Count(daily, want) != 1 {
			t.Errorf("expected %q once on the console and in the daily log", want)
		}
	}
	t.Log("\n" + report)
	t.Log(string(output))
}
