package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"deepseek-asr-openai-adapter/internal/config"
)

// Serve a real HTTP/1.1 exchange over net.Pipe without opening a port.
type pipeListener struct {
	conn   net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *pipeListener) Accept() (net.Conn, error) {
	if c := l.conn; c != nil {
		l.conn = nil
		return c, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (*pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

func TestServeShutdown(t *testing.T) {
	for _, mode := range []string{"graceful", "forced", "accept error"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			server, client := net.Pipe()
			defer client.Close()
			ln := &pipeListener{conn: server, closed: make(chan struct{})}
			defer ln.Close()
			started := make(chan context.Context, 1)
			release := make(chan struct{}, 1)
			defer close(release)
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				started <- r.Context()
				<-release // Hold cleanup open even after cancellation.
				w.WriteHeader(http.StatusNoContent)
			})
			grace := time.Second
			if mode == "forced" {
				grace = 50 * time.Millisecond
			}
			done := make(chan error, 1)
			go func() { done <- serveWithGrace(ctx, config.Config{}, ln, handler, grace) }()

			if err := client.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			request := "GET / HTTP/1.1\r\nHost: test\r\nConnection: close\r\n\r\n"
			if mode != "graceful" {
				// No background read can detect socket closure with a pending body.
				request = "POST / HTTP/1.1\r\nHost: test\r\nContent-Length: 2\r\n\r\nx"
			}
			if _, err := io.WriteString(client, request); err != nil {
				t.Fatal(err)
			}
			var req context.Context
			select {
			case req = <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("handler did not start")
			}
			var wantErr error
			if mode == "accept error" {
				wantErr = net.ErrClosed
				ln.Close()
			} else {
				cancel()
			}
			select {
			case <-ln.closed:
			case <-time.After(2 * time.Second):
				t.Fatal("shutdown did not stop accepting requests")
			}
			if mode == "graceful" {
				if req.Err() != nil {
					t.Fatal("request canceled during graceful drain")
				}
				release <- struct{}{}
				response, err := io.ReadAll(client)
				if err != nil || !strings.HasPrefix(string(response), "HTTP/1.1 204 ") {
					t.Fatalf("incomplete response: %q, %v", response, err)
				}
			} else {
				select {
				case <-req.Done():
				case <-time.After(2 * time.Second):
					t.Error("active request was not canceled after server close")
				}
				select {
				case err := <-done:
					t.Fatalf("serve returned before handler cleanup: %v", err)
				case <-time.After(10 * time.Millisecond):
				}
				release <- struct{}{}
			}
			select {
			case err := <-done:
				if !errors.Is(err, wantErr) {
					t.Fatalf("serve returned %v; want %v", err, wantErr)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("serve did not return after cleanup")
			}
		})
	}
}
