package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

// В тесте HTTP-клиент и сервер обмениваются байтами без открытия порта ОС.
type pipeListener struct {
	net.Conn
	once sync.Once
	done chan struct{}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	var conn net.Conn
	l.once.Do(func() { conn = l.Conn })
	if conn != nil {
		return conn, nil
	}
	<-l.done
	return nil, net.ErrClosed
}
func (l *pipeListener) Close() error   { close(l.done); return nil }
func (l *pipeListener) Addr() net.Addr { return l.LocalAddr() }

func pipeClient(t *testing.T, h http.Handler) *http.Client {
	t.Helper()
	srv := server(h)
	a, b := net.Pipe()
	l := &pipeListener{Conn: a, done: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	transport := &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return b, nil }}
	t.Cleanup(func() {
		transport.CloseIdleConnections()
		srv.Close()
		a.Close()
		b.Close()
		if err := <-done; err != http.ErrServerClosed {
			t.Error(err)
		}
	})
	return &http.Client{Transport: transport, Timeout: 3 * time.Second}
}

func TestHTTPExchange(t *testing.T) {
	c := cache.New()
	api := pipeClient(t, handler.New(service.New(c)))
	diag := pipeClient(t, handler.Debug(c))
	const gw = `{"sn":"G1","name":"Gate","ver":"1.0"}`
	const packet = `{"logdt":"2026-12-21 11:00:00","device":[{"channel":1,"id":"1","node":[{"name":8,"value":13.65,"unit":"V"}]}]}`
	for _, tc := range []struct {
		client             *http.Client
		method, path, body string
		status             int
		want               string
	}{
		{diag, "GET", "/health", "", 200, "ok"},
		{api, "POST", "/gateway", gw, 201, ""},
		{api, "GET", "/gateway/G1", "", 200, gw},
		{api, "POST", "/realdata/G1", packet, 201, ""},
		{api, "GET", "/debug/realdata", "", 404, ""},
		{diag, "GET", "/debug/realdata", "", 200, packet},
		{diag, "GET", "/debug/requests", "", 200, "/realdata/G1"},
	} {
		r, err := http.NewRequest(tc.method, "http://stand"+tc.path, strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		resp, err := tc.client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != tc.status || !strings.Contains(string(body), tc.want) {
			t.Fatalf("%s: %v %d %s", tc.path, err, resp.StatusCode, body)
		}
	}
}
