package handler_test

import (
	"net/http"
	"strings"
	"testing"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

func TestPanel(t *testing.T) {
	c := cache.New()
	api := handler.New(service.New(c))
	panel := handler.Debug(c)
	check := func(h http.Handler, m, path, body string, status int, contains string) {
		t.Helper()
		w := call(h, m, path, body, "")
		if w.Code != status || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s %s: %d %.150s", m, path, w.Code, w.Body.String())
		}
	}
	for path, match := range map[string]string{"/": "Диагностика BMS", "/app.css": "#metrics", "/app.js": "debug/"} {
		check(panel, "GET", path, "", 200, match)
		check(api, "GET", path, "", 404, "")
	}
	check(api, "POST", "/gateway", gateway, 201, "")
	check(api, "POST", "/device/G1", "{}", 406, "")
	check(panel, "GET", "/debug/requests", "", 200, "expected device array")
	before := len(c.Requests())
	testGate := strings.Replace(gateway, "Gate", "Sandbox", 1)
	for _, tc := range []struct {
		m, path, body string
		status        int
		want          string
	}{
		{"POST", "/gateway", testGate, 201, ""},
		{"GET", "/gateway/G1", "", 200, "Sandbox"},
		{"POST", "/device/G1", devices, 201, ""},
		{"GET", "/device/G1", "", 200, "PBAT600"},
		{"POST", "/realdata/G1", data, 201, ""},
		{"POST", "/alarmdata/G1", alarm, 201, ""},
		{"GET", "/calldata/G1", "", 200, "node"},
		{"DELETE", "/calldata/G1", `{"node":[]}`, 204, ""},
		{"GET", "/downfile/G1", "", 200, "node"},
		{"PUT", "/downfile/G1", `{"node":[{"status":1}]}`, 201, ""},
	} {
		check(panel, tc.m, "/test"+tc.path, tc.body, tc.status, tc.want)
	}
	check(panel, "GET", "/sandbox/debug/requests", "", 200, "/downfile/G1")
	check(panel, "GET", "/sandbox/debug/realdata", "", 200, "13.65")
	check(panel, "GET", "/live/gateway/G1", "", 200, "Office")
	check(panel, "POST", "/live/gateway", testGate, 405, "")
	check(panel, "GET", "/live/gateway/G1", "", 200, gateway)
	check(panel, "GET", "/live/device/G1", "", 404, "")
	if len(c.Requests()) != before || len(c.Snapshot(cache.RealData))+len(c.Snapshot(cache.Alarms)) != 0 {
		t.Fatal("panel modified live cache")
	}
}
