package handler_test

import (
	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func jobPost(h http.Handler, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("X-BMS-Panel", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const interval = `"startdt":"2026-12-21 10:59:00","enddt":"2026-12-21 11:01:00"`
const createArchive = `{"sn":"G1","kind":"archive",` + interval + `}`
const createProbe = `{"sn":"G1","kind":"probe"}`
const ack = `{"node":[{` + interval + `}]}`

func TestArchiveLifecycle(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	ui := handler.Debug(c)
	check := func(s http.Handler, m, path, b string, status int, want string) {
		t.Helper()
		w := call(s, m, path, b, "")
		if w.Code != status || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("%s %s got %d %s", m, path, w.Code, w.Body)
		}
	}
	for _, p := range []string{"/calldata/G0", "/downfile/G0"} {
		check(h, "GET", p, "", 404, "")
	}
	check(h, "POST", "/debug/jobs", createArchive, 404, "")
	check(ui, "POST", "/debug/jobs", createArchive, 403, "")
	check(h, "POST", "/gateway", gateway, 201, "")
	for _, tc := range []struct {
		body   string
		status int
	}{
		{strings.Replace(createArchive, "10:59", "11:59", 1), 400},
		{createArchive, 201}, {createArchive, 409},
	} {
		if r := jobPost(ui, "/debug/jobs", tc.body); r.Code != tc.status {
			t.Fatalf("%d %s", r.Code, r.Body)
		}
	}
	check(ui, "GET", "/live/calldata/G1", "", 200, interval)
	if c.Queue().Jobs[0].State != "queued" {
		t.Fatal("preview consumed job")
	}
	check(h, "DELETE", "/calldata/G1", ack, 406, "")
	check(h, "GET", "/calldata/G1", "", 200, interval)
	check(h, "GET", "/calldata/G1", "", 200, interval)
	check(h, "POST", "/realdata/G1", data, 201, "")
	check(h, "POST", "/realdata/G1", strings.Replace(data, "11:00", "09:00", 1), 201, "")
	check(h, "DELETE", "/calldata/G1", strings.Replace(ack, "10:59", "10:00", 1), 406, "")
	check(h, "GET", "/calldata/G1", "", 200, interval)
	check(h, "DELETE", "/calldata/G1", ack, 204, "")
	check(h, "DELETE", "/calldata/G1", ack, 204, "")
	check(h, "GET", "/calldata/G1", "", 200, `"node":[]`)
	if j := c.Queue().Jobs[0]; j.State != "done" || j.Packets != 1 {
		t.Fatal(j)
	}
	check(ui, "POST", "/test/gateway", gateway, 201, "")
	if jobPost(ui, "/sandbox/debug/jobs", createArchive).Code != 201 {
		t.Fatal("sandbox job failed")
	}
	check(ui, "GET", "/test/calldata/G1", "", 200, interval)
	check(h, "GET", "/calldata/G1", "", 200, `"node":[]`)
	if jobPost(ui, "/sandbox/debug/jobs", `{"kind":"cancel","id":1}`).Code != 204 {
		t.Fatal("cancel failed")
	}
	check(ui, "GET", "/test/calldata/G1", "", 200, `"node":[]`)
}

func TestOneShotProbe(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	ui := handler.Debug(c)
	call(h, "POST", "/gateway", gateway, "")
	if jobPost(ui, "/debug/jobs", createProbe).Code != 201 {
		t.Fatal("arm")
	}
	if call(h, "POST", "/realdata/G1", "{}", "").Code != 406 {
		t.Fatal("invalid reading")
	}
	if call(h, "POST", "/realdata/other", data, "").Code != 201 {
		t.Fatal("wrong gateway")
	}
	var wg sync.WaitGroup
	var notifications atomic.Int32
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch call(h, "POST", "/realdata/G1", data, "").Code {
			case 426:
				notifications.Add(1)
			case 201:
			default:
				t.Error("unexpected code")
			}
		}()
	}
	wg.Wait()
	if notifications.Load() != 1 || c.Latest(cache.RealData, "G1") == nil {
		t.Fatal("426 must be issued once after saving")
	}
	call(ui, "GET", "/live/downfile/G1", "", "")
	if c.Queue().Jobs[0].State != "sent426" {
		t.Fatal("preview consumed probe")
	}
	w := call(h, "GET", "/downfile/G1", "", "")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"node":[]}` || c.Queue().Jobs[0].State != "polled" {
		t.Fatal("probe failed")
	}
	if call(h, "PUT", "/downfile/G1", `{"node":[{"status":9}]}`, "").Code != 406 {
		t.Fatal("bad status")
	}
	if call(h, "PUT", "/downfile/G1", `{"node":[{"status":1},{"status":"2"}]}`, "").Code != 201 || len(c.Queue().Reports) != 2 {
		t.Fatal("missing reports")
	}
}
