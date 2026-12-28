package app

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type balanceTransport func(*http.Request) (*http.Response, error)

func (f balanceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCommandLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.yaml")
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = balanceTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("secret"))}, nil
	})
	for _, tc := range []struct{ setting, usage, denied string }{
		{"", "Usage:", "denied access"},
		{"language: en-US", "Usage:", "denied access"},
		{"language: zh-CN", "用法：", "拒绝访问"},
		{"language: ja-JP", "使い方：", "拒否"},
		{"language: ko-KR", "사용법:", "거부"},
		{"language: ru-RU", "Запуск:", "отказал"},
	} {
		data := tc.setting + "\nauth: {mode: fixed, adapter_key: local, deepseek_api_key: test-secret}\n"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := command([]string{"--help", "--config", path}, &out); err != nil || !strings.HasPrefix(out.String(), tc.usage) || !strings.Contains(out.String(), "--check-key") || strings.Contains(out.String(), "secret") {
			t.Errorf("%q: unexpected help: %q, %v", tc.setting, out.String(), err)
		}
		err := command([]string{"--config", path, "--check-key"}, &out)
		if err == nil || !strings.Contains(err.Error(), tc.denied) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: check-key error: %v", tc.setting, err)
		}
	}
}

func TestCheckKeyOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.yaml")
	config := "language: zh-CN\nauth: {mode: fixed, adapter_key: local, deepseek_api_key: test-secret, check_on_start: false}\nffmpeg_path: nonexistent"
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	oldTransport, oldWriter := http.DefaultTransport, log.Writer()
	defer func() { http.DefaultTransport = oldTransport; log.SetOutput(oldWriter) }()
	var output bytes.Buffer
	log.SetOutput(&output)
	for _, tc := range []struct {
		status     int
		body, want string
		ok         bool
	}{
		{200, `{"is_available":true,"balance_infos":[{"total_balance":"secret"}]}`, "有效", true},
		{200, `{"is_available":false}`, "无可用余额", false},
		{401, "secret", "拒绝访问", false},
		{429, "secret", "过于频繁", false},
		{504, "secret", "超时", false},
		{500, "secret", "无法确认", false},
	} {
		output.Reset()
		calls := 0
		http.DefaultTransport = balanceTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.String() != "https://api.deepseek.com/user/balance" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer test-secret" {
				t.Error("unexpected key check destination or credentials")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		err := command([]string{"--config", path, "--check-key"}, io.Discard)
		if err != nil {
			output.WriteString(err.Error())
		}
		if calls != 1 || (err == nil) != tc.ok || !strings.Contains(output.String(), tc.want) || strings.Contains(output.String(), "secret") {
			t.Fatalf("unexpected key check result: %s", output.String())
		}
	}
}
