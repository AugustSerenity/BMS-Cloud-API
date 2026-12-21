package handler_test

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/model"
	"bms-cloud-api/internal/service"
)

func TestRecallOptions(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	panel := handler.Debug(c)
	const route = "/debug/recall"
	const get = "/calldata/G1"
	if call(h, "GET", route, "", "").Code != 404 || call(panel, "POST", route, "{}", "").Code != 403 {
		t.Fatal("settings exposed")
	}
	for _, bad := range []string{"null", "{}{}", `{"bad":1}`, `{"pretty":1}`} {
		if jobPost(panel, route, bad).Code != 400 {
			t.Fatal(bad)
		}
	}
	call(h, "POST", "/gateway", gateway, "")
	if r := call(h, "GET", get, "", ""); r.Body.String() != "{\"node\":[]}\n" {
		t.Fatal(r.Body)
	}
	for _, body := range []string{createArchive, strings.Replace(createArchive, "10:59", "10:58", 1)} {
		if jobPost(panel, "/debug/jobs", body).Code != 201 {
			t.Fatal(body)
		}
	}
	for mask := 15; mask >= 0; mask-- {
		opt := model.RecallOptions{NoCharset: mask&1 != 0, NoLF: mask&2 != 0, Pretty: mask&4 != 0, FirstOnly: mask&8 != 0}
		b, _ := json.Marshal(opt)
		if jobPost(panel, route, string(b)).Code != 200 || c.Recall() != opt {
			t.Fatal(mask)
		}
		if mask == 15 {
			call(panel, "GET", "/live"+get, "", "")
			if c.Queue().Jobs[0].State != "queued" {
				t.Fatal("preview")
			}
		}
		r := httptest.NewRequest("GET", get, nil)
		r.Header.Set("Accept", "application/json;")
		r.Header.Set("Authorization", "secret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		raw := w.Body.String()
		ct := "application/json"
		if !opt.NoCharset {
			ct += "; charset=utf-8"
		}
		want := 2
		if opt.FirstOnly {
			want = 1
		}
		if w.Code != 200 || !json.Valid([]byte(raw)) || strings.Count(raw, "startdt") != want || strings.HasSuffix(raw, "\n") == opt.NoLF || strings.Contains(raw, "\n  ") != opt.Pretty || w.Header().Get("Content-Type") != ct {
			t.Fatalf("%d: %s %s", mask, ct, raw)
		}
		if opt.FirstOnly && (c.Queue().Jobs[1].State != "queued" || !strings.Contains(raw, "10:59")) {
			t.Fatal("unissued interval")
		}
		logs := c.Requests()
		x := logs[len(logs)-1]
		if x.ResponseBody != raw || x.ResponseBytes != len(raw) || x.ResponseHeaders["Content-Length"][0] != strconv.Itoa(len(raw)) || x.RequestHeaders["Accept"][0] != "application/json;" || x.RequestHeaders["Authorization"][0] == "secret" || x.Wire != 0 || *x.Recall != opt {
			t.Fatal(x)
		}
		if mask == 0 && len(raw) != 139 {
			t.Fatal(len(raw))
		}
	}
	jobPost(panel, "/sandbox"+route, `{"no_lf":true}`)
	if c.Recall().NoLF {
		t.Fatal("settings crossed cache boundary")
	}
	if jobPost(panel, route, `{"first_only":true}`).Code != 200 {
		t.Fatal("save")
	}
	if call(h, "DELETE", get, ack, "").Code != 204 {
		t.Fatal("ack")
	}
	if got := call(h, "GET", get, "", "").Body.String(); !strings.Contains(got, "10:58") || len(got) != 75 {
		t.Fatal(got)
	}
}

func TestResponseCaptureLimit(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	b := strings.Replace(gateway, "Gate", strings.Repeat("x", 70000), 1)
	c.Save(cache.Gateways, "G1", json.RawMessage(b))
	w := call(h, "GET", "/gateway/G1", "", "")
	rec := c.Requests()[0]
	if len(rec.ResponseBody) != 65536 || !rec.ResponseTruncated || rec.ResponseBytes != w.Body.Len() || !strings.HasPrefix(w.Body.String(), rec.ResponseBody) {
		t.Fatal(rec.ResponseBytes)
	}
}
