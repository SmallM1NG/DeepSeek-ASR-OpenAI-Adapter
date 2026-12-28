package usage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/eventlog"
	"deepseek-asr-openai-adapter/internal/i18n"
	"deepseek-asr-openai-adapter/internal/identity"
)

func TestSessionLanguages(t *testing.T) {
	english := []string{"Received", "Uploaded", "preprocessing", "unavailable", "wait 250 ms for retry 1", "upstream", "Completed", "total ", "This call", "audio 1.300 s → 2 s billable", "est. CNY 0.000217", "This run"}
	for _, tc := range []struct {
		lang i18n.Language
		want []string
	}{
		{"", english},
		{i18n.English, english},
		{i18n.Chinese, []string{"收到请求", "上传完成", "预处理", "服务暂不可用", "250 ms 后第 1 次重试", "上游耗时", "转写完成", "本次费用", "识别 1.300 秒 → 计费 2 秒", "预估 ¥0.000217", "会话累计"}},
		{i18n.Japanese, []string{"受信", "受領完了", "前処理", "一時利用不可", "250 ms 後に 1 回目の再試行", "API 応答", "処理時間", "課金対象 2 秒", "概算 0.000217 人民元", "今回の実行"}},
		{i18n.Korean, []string{"요청 수신", "업로드 완료", "전처리", "일시 이용 불가", "250 ms 후 1번째 재시도", "API 응답", "처리 시간", "과금 대상 2초", "예상 0.000217위안", "이번 실행"}},
		{i18n.Russian, []string{"Запрос", "Загружено", "Подготовка", "сервис недоступен", "через 250 ms, попытка №1", "ответ API", "время запроса", "к оплате 2 с", "около 0.000217 CNY", "За сеанс"}},
	} {
		t.Run(string(tc.lang), func(t *testing.T) {
			var output bytes.Buffer
			s := New(log.New(&output, "", 0), 0.39, tc.lang)
			_, req := s.Begin(context.Background())
			req.Uploaded(1536, "WAV")
			req.Prepared(1300*time.Millisecond, 1, time.Millisecond)
			req.Retry(1, 503, 1, 250*time.Millisecond)
			req.Confirm(1, 1300*time.Millisecond, 110*time.Millisecond)
			req.Finish(200, "")

			got := output.String()
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in report: %s", want, got)
				}
			}
			if strings.Contains(got, "%!") || strings.Contains(got, "1/1") || strings.Count(got, "0.000217") != 2 ||
				strings.Contains(got, "¥") && strings.Contains(got, "CNY") {
				t.Errorf("incorrect formatting or cost: %s", got)
			}
			levels := []string{"INFO", "OK", "OK", "WARN", "OK", "OK", "OK", "INFO"}
			lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
			if len(lines) != len(levels) {
				t.Fatalf("unexpected event count: %s", got)
			}
			for i, line := range lines {
				scope := "[#0001]"
				if i == len(lines)-1 {
					scope = "[STATS]"
				}
				prefix := fmt.Sprintf("  %-5s  %s  ", levels[i], scope)
				if len(line) < 8 || !strings.HasPrefix(line[8:], prefix) {
					t.Errorf("missing level or scope in %q", line)
				}
			}
		})
	}
}

func TestDurationAndCostPrecision(t *testing.T) {
	for d, want := range map[time.Duration]string{
		400 * time.Microsecond: "<1 ms", 381 * time.Millisecond: "381 ms",
		999500 * time.Microsecond: "1 s", 1728 * time.Millisecond: "1.728 s",
		59999500 * time.Microsecond: "00:01:00", 825824 * time.Millisecond: "00:13:45.824",
		101*time.Hour + time.Second: "101:00:01",
	} {
		if got := Elapsed(d); got != want {
			t.Errorf("Elapsed(%v) = %q; want %q", d, got, want)
		}
	}
	s := New(log.Default(), 0.39, i18n.Chinese)
	for _, tc := range []struct {
		cny       float64
		precision int
		want      string
	}{
		{0, 6, "预估 ¥0.000000"}, {0.00000001, 6, "预估 < ¥0.000001"},
		{s.cost(2), 4, "预估 ¥0.000217"}, {s.cost(1022), 6, "预估 ¥0.110717"},
		{s.cost(1022), 4, "预估 ¥0.1107"}, {s.cost(1137), 4, "预估 ¥0.1232"},
	} {
		if got := s.estimate(tc.cny, tc.precision); got != tc.want {
			t.Errorf("estimate(%g, %d) = %q; want %q", tc.cny, tc.precision, got, tc.want)
		}
	}
}

func TestRequestAndCumulativeEstimates(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.Chinese, i18n.Japanese, i18n.Korean, i18n.Russian} {
		t.Run(string(lang), func(t *testing.T) {
			var output bytes.Buffer
			s := New(log.New(&output, "", 0), 0.39, lang)
			if err := s.EnablePersistence(filepath.Join(t.TempDir(), "stats.json")); err != nil {
				t.Fatal(err)
			}
			// Seed 41 earlier requests and 355 in this run. The next call bills
			// two seconds; neither aggregate is an extra charge for that call.
			s.previous = snapshot{Version: identity.Version, Success: 41, Elapsed: 41 * 433 * time.Millisecond,
				Audio: 92512 * time.Millisecond, Seconds: 115, Cost: s.cost(115)}
			s.seq.Store(355)
			s.total = totals{success: 355, elapsed: 355 * 433 * time.Millisecond, audio: 824096 * time.Millisecond, seconds: 1020}
			_, req := s.Begin(context.Background())
			req.Confirm(1, 1728*time.Millisecond, 350*time.Millisecond)
			req.started = time.Now().Add(-381 * time.Millisecond)
			req.Finish(200, "")
			got := output.String()
			t.Log("\n" + got)
			lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
			want := [][]string{
				{"INFO   [#0356]", lang.Text(i18n.UsageReceived), "POST /v1/audio/transcriptions"},
				{"OK     [#0356]", lang.Text(i18n.UsageConfirmed), "1.728", "350 ms"},
				{"OK     [#0356]", lang.Text(i18n.UsageTranscribed), "HTTP 200"},
				{"OK     [#0356]", lang.Text(i18n.UsageBilling), "1.728", "→", lang.Format(i18n.UsageBillable, 2), "0.000217"},
				{"INFO   [STATS]", lang.Text(i18n.UsageSession), "356", "00:13:46", "0.1107"},
				{"INFO   [STATS]", lang.Text(i18n.UsageHistory), "397", "00:15:18", "0.1232"},
			}
			if len(lines) != len(want) || strings.Contains(got, "%!") {
				t.Fatalf("unexpected request layout: %s", got)
			}
			for i, parts := range want {
				for _, part := range parts {
					if !strings.Contains(lines[i], part) {
						t.Errorf("missing %q in %q", part, lines[i])
					}
				}
			}
		})
	}
}

func TestUploadUnitsAndLocalizedProgress(t *testing.T) {
	var output bytes.Buffer
	s := New(log.New(&output, "", 0), 0, i18n.Chinese)
	_, req := s.Begin(context.Background())
	for _, tc := range []struct {
		size int64
		want string
	}{
		{14, "14 B"}, {1023, "1023 B"}, {1024, "1.0 KiB"}, {1536, "1.5 KiB"},
		{1 << 20, "1.0 MiB"}, {5 << 19, "2.5 MiB"},
	} {
		output.Reset()
		req.Uploaded(tc.size, "WAV")
		if !strings.Contains(output.String(), "上传完成    WAV  ·  "+tc.want) {
			t.Errorf("bad upload size for %d bytes: %s", tc.size, output.String())
		}
	}
	req.Progress(eventlog.Warn, i18n.UsageRetry, i18n.UsageRetryDelay, Elapsed(time.Second), 2)
	if !strings.Contains(output.String(), "WARN   [#0001]  上游重试    1 s 后第 2 次重试") {
		t.Errorf("missing localized progress: %s", output.String())
	}
}

func TestChunksCompleteOutOfOrder(t *testing.T) {
	var output bytes.Buffer
	s := New(log.New(&output, "", 0), 0.39, i18n.Chinese)
	_, req := s.Begin(context.Background())
	const chunks = 32
	req.Prepared(chunks*time.Second, chunks, time.Millisecond)
	req.Retry(2, 429, 1, 500*time.Millisecond)
	// The last chunk completes first. Let the other workers race for the log.
	req.Confirm(chunks, time.Second, time.Millisecond)
	var wg sync.WaitGroup
	for i := 1; i < chunks; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req.Confirm(i, time.Second, time.Millisecond)
		}()
	}
	wg.Wait()
	req.Finish(200, "")
	got := output.String()
	for _, want := range []string{
		"OK     [#0001]  音频就绪", "32 个分片",
		"WARN   [#0001]  上游重试    第 2 片  ·  HTTP 429 请求限流  ·  500 ms 后第 1 次重试",
		"1/32  ·  第 32 片", "OK     [#0001]  转写完成", "OK     [#0001]  本次费用", "计费 32 秒",
		"INFO   [STATS]  会话累计",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	rows := regexp.MustCompile(`OK +\[#0001\] +分片完成 +(\d+)/32  ·  第 (\d+) 片`).FindAllStringSubmatch(got, -1)
	if len(rows) != chunks {
		t.Fatalf("missing chunk reports: %s", got)
	}
	seen := make(map[string]bool)
	for i, row := range rows {
		if row[1] != strconv.Itoa(i+1) || seen[row[2]] {
			t.Errorf("out-of-order counter or repeated index: %q", row[0])
		}
		seen[row[2]] = true
	}
}

func TestHTTPAndUnbilledFailures(t *testing.T) {
	var output bytes.Buffer
	s := New(log.New(&output, "", 0), 0.39, i18n.Chinese)
	s.HTTP("/v1/models", 200, "", "unexpected success reason", time.Millisecond)
	s.HTTP("其他请求", 404, "not_found", "未知端点。", 2*time.Millisecond)
	s.HTTP("/v1/key/check", 502, "upstream_error", "验证失败。", 3*time.Millisecond)
	if s.total != (totals{}) || s.seq.Load() != 0 {
		t.Fatal("HTTP endpoints must not change transcription counters")
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	_, req := s.Begin(ctx)
	cancel(errors.New("private cancellation cause"))
	req.Finish(499, "client_disconnected")
	_, req = s.Begin(context.Background())
	req.FinishWithReason(401, "invalid_api_key", "令牌无效。")
	got := output.String()
	for _, want := range []string{
		"OK     [HTTP]   请求成功    /v1/models  ·  HTTP 200  ·  1 ms",
		"WARN   [HTTP]   请求失败    其他请求  ·  HTTP 404 not_found  ·  2 ms",
		"WARN   [HTTP]   失败原因    未知端点。",
		"ERROR  [HTTP]   请求失败    /v1/key/check  ·  HTTP 502 upstream_error  ·  3 ms",
		"ERROR  [HTTP]   失败原因    验证失败。",
		"WARN   [#0001]  请求取消    HTTP 499 client_disconnected",
		"WARN   [#0001]  失败原因    客户端取消了请求。",
		"WARN   [#0002]  请求失败    HTTP 401 invalid_api_key  ·  耗时",
		"WARN   [#0002]  失败原因    令牌无效。",
		"INFO   [STATS]  会话累计    成功 0 / 失败 2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	for _, unwanted := range []string{"private", "unexpected", "¥", "0.000", "计费", "预估", "历史累计"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in report: %s", unwanted, got)
		}
	}
}

// The logger serializes writes. Keep write boundaries to check that a request's
// result, reason, estimate and aggregates are emitted as one record.
type logBatches []string

func (b *logBatches) Write(p []byte) (int, error) {
	*b = append(*b, string(p))
	return len(p), nil
}

func TestConcurrentRequestsAndPartialUsage(t *testing.T) {
	var output logBatches
	s := New(log.New(&output, "", 0), 0.39, i18n.Chinese)
	if err := s.EnablePersistence(filepath.Join(t.TempDir(), "stats.json")); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, req := s.Begin(context.Background())
			if From(ctx) != req {
				t.Error("missing request context")
			}
			req.Prepared(2*time.Second, 2, time.Millisecond)
			req.Confirm(1, 100*time.Millisecond, time.Second)
			if i%2 == 0 {
				req.Confirm(2, 1900*time.Millisecond, time.Second)
				req.Finish(200, "")
			} else {
				// Already successful chunks count despite the overall failure.
				req.FinishWithReason(502, "upstream_error", "上游响应无效。")
			}
		}()
	}
	wg.Wait()
	total := s.total
	if total.success != 5 || total.failed != 5 || total.audio != 10500*time.Millisecond || total.seconds != 20 {
		t.Fatalf("bad per-chunk rounding or aggregation: %+v", total)
	}
	got := strings.Join(output, "")
	for _, want := range []string{"成功 5 / 失败 5", "预估 ¥0.002167", "HTTP 502 upstream_error", "平均 "} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in report", want)
		}
	}
	batches := make(map[string]int)
	for _, batch := range output {
		if !strings.Contains(batch, "HTTP ") {
			continue
		}
		scope := strings.Fields(batch)[2]
		batches[scope]++
		want := []string{"OK     " + scope + "  转写完成", "OK     " + scope + "  本次费用"}
		if strings.Contains(batch, "HTTP 502") {
			want = []string{
				"ERROR  " + scope + "  请求失败    HTTP 502 upstream_error",
				"ERROR  " + scope + "  失败原因    上游响应无效。",
				"WARN   " + scope + "  分片费用    已计入 1 片  ·  识别 0.100 秒 → 计费 1 秒  ·  预估 ¥0.000108",
			}
		}
		want = append(want, "INFO   [STATS]  会话累计", "INFO   [STATS]  历史累计")
		lines := strings.Split(strings.TrimSuffix(batch, "\n"), "\n")
		if len(lines) != len(want) {
			t.Fatalf("incomplete result batch for %s: %s", scope, batch)
		}
		for j, line := range lines {
			if !strings.Contains(line, want[j]) {
				t.Errorf("missing %q in %q", want[j], line)
			}
		}
	}
	for i := 1; i <= 10; i++ {
		scope := fmt.Sprintf("[#%04d]", i)
		if batches[scope] != 1 {
			t.Errorf("want one result batch for %s, got %d", scope, batches[scope])
		}
	}
}
