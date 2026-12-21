package handler_test

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

const gateway = `{"sn":"G1","name":"Gate","ver":"1.0","site":{"name":"Office","longitude":"37.62"}}`
const devices = `{"device":[{"channel":1,"id":"1","name":"PBAT600"}]}`
const data = `{"logdt":"2026-12-21 11:00:00","device":[{"channel":1,"id":"01","node":[{"name":8,"value":13.65,"unit":"V"},{"name":"Comm_Status","value":"1"}]}]}`
const alarm = `{"node":[{"logdt":"2026-12-21 11:00:00","channel":"1","device":1,"flag":1,"type":0,"threshold_value":14}]}`

func call(h http.Handler, m, path, b, enc string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(m, path, strings.NewReader(b))
	r.Header.Set("Content-Encoding", enc)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestProtocol(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	for _, tc := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"GET", "/gateway/G1", "", 404, ""},
		{"GET", "/device/G1", "", 404, ""},
		{"POST", "/gateway", gateway, 201, ""},
		{"GET", "/gateway/G1", "", 200, gateway},
		{"POST", "/device/G1", devices, 201, ""},
		{"GET", "/device/G1", "", 200, devices},
		{"POST", "/realdata/G1", data, 201, ""},
		{"POST", "/alarmdata/G1", alarm, 201, ""},
		{"GET", "/calldata/G1", "", 200, `{"node":[]}`},
		{"DELETE", "/calldata/G1", `{"node":[]}`, 204, ""},
		{"GET", "/downfile/G1", "", 200, `{"node":[]}`},
		{"PUT", "/downfile/G1", `{"node":[{"status":"1"}]}`, 201, ""},
		{"GET", "/debug/requests", "", 404, ""},
		{"GET", "/health", "", 404, ""},
		{"POST", "/gateway", `{}`, 406, ""},
		{"POST", "/device/G1", `{"device":[{}]}`, 406, ""},
		{"POST", "/alarmdata/G1", `{"node":[{}]}`, 406, ""},
		{"POST", "/realdata/G1", strings.Replace(data, "13.65", "null", 1), 406, ""},
		{"POST", "/realdata/G1", data + "{}", 406, ""},
		{"POST", "/realdata/G1", data, 201, ""},
		{"GET", "/gateway/G2", "", 404, ""},
	} {
		got := call(h, tc.method, tc.path, tc.body, "")
		if got.Code != tc.status || tc.want != "" && strings.TrimSpace(got.Body.String()) != tc.want {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, got.Code, got.Body)
		}
	}
	debug := handler.Debug(c)
	for _, path := range []string{"/health", "/debug/gateways", "/debug/devices", "/debug/realdata", "/debug/alarms", "/debug/requests"} {
		w := call(debug, "GET", path, "", "")
		if w.Code != 200 || !json.Valid(w.Body.Bytes()) || path != "/health" && !strings.Contains(w.Body.String(), "G1") {
			t.Error(path, w.Body)
		}
	}
	if len(c.Snapshot(cache.RealData)["G1"]) != 2 || len(c.Snapshot(cache.Alarms)["G1"]) != 1 {
		t.Error("wrong history")
	}
}

func TestCompressionAndLimits(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	z.Write([]byte(data))
	z.Close()
	if w := call(h, "POST", "/realdata/G1", b.String(), "deflate"); w.Code != 201 || !c.Requests()[0].Base64 {
		t.Error(w.Code)
	}
	b.Reset()
	f, _ := flate.NewWriter(&b, flate.DefaultCompression)
	f.Write([]byte(data))
	f.Close()
	if w := call(h, "POST", "/realdata/G1", b.String(), "deflate"); w.Code != 201 {
		t.Error(w.Code)
	}
	huge := strings.Repeat("x", 1<<20+1)
	b.Reset()
	z.Reset(&b)
	z.Write([]byte(huge))
	z.Close()
	for _, tc := range []struct {
		body, enc string
		status    int
	}{{huge, "", 413}, {b.String(), "deflate", 413}, {"abc", "gzip", 415}, {"bad", "deflate", 406}} {
		if w := call(h, "POST", "/realdata/G1", tc.body, tc.enc); w.Code != tc.status {
			t.Error(w.Code)
		}
	}
	rec := c.Requests()[2]
	if !rec.Truncated || len(rec.Body) != 64<<10 || rec.Status != 413 {
		t.Error("preview limit")
	}
}

func TestConcurrentTelemetry(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	debug := handler.Debug(c)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 16; n++ {
				if w := call(h, "POST", "/realdata/G1", data, ""); w.Code != 201 {
					t.Error(w.Code)
				}
				call(debug, "GET", "/debug/realdata", "", "")
				_ = c.Requests()
			}
		}()
	}
	wg.Wait()
	if len(c.Requests()) != 100 || len(c.Snapshot(cache.RealData)["G1"]) != 10 {
		t.Error("retention")
	}
}

func TestEventLimit(t *testing.T) {
	c := cache.New()
	for i := 0; i < 1002; i++ {
		c.Save(cache.Alarms, "A", json.RawMessage(fmt.Sprint(i)))
	}
	c.Save(cache.Alarms, "B", json.RawMessage("42"))
	events := c.Snapshot(cache.Alarms)
	if len(events["A"]) != 1000 || string(events["A"][0]) != "2" || string(events["B"][0]) != "42" {
		t.Fatal("retention per gateway")
	}
}
