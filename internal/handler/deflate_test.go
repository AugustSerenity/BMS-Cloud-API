package handler_test

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"strings"
	"testing"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

func compressBody(t *testing.T, body string) string {
	t.Helper()
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	if _, err := z.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestDeflateTerminator(t *testing.T) {
	c := cache.New()
	h := handler.New(service.New(c))
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/gateway", gateway + "\x00", 201},
		{"/device/G1", devices + "\x00", 201},
		{"/realdata/G1", data + "\x00", 201},
		{"/alarmdata/G1", alarm + "\x00", 201},
		{"/gateway", gateway + "\x00\x00", 406},
		{"/gateway", strings.Replace(gateway, "Gate", "Ga\x00te", 1), 406},
		{"/gateway", gateway + "garbage\x00", 406},
		{"/gateway", "{}\x00", 406},
	} {
		body := compressBody(t, tc.body)
		got := call(h, "POST", tc.path, body, "deflate")
		if got.Code != tc.status {
			t.Errorf("%s: got %d %s want %d", tc.path, got.Code, got.Body, tc.status)
		}
		logs := c.Requests()
		last := logs[len(logs)-1]
		if tc.status == 201 && (!last.TrailingNUL || last.Decoded != strings.TrimSuffix(tc.body, "\x00")) {
			t.Fatal("wrong decoded preview")
		}
		if logs[len(logs)-1].Body != base64.StdEncoding.EncodeToString([]byte(body)) {
			t.Fatal("wire bytes changed")
		}
	}
	if got := call(h, "GET", "/gateway/G1", "", ""); strings.TrimSpace(got.Body.String()) != gateway {
		t.Error("wrong cached gateway")
	}
	if got := call(h, "POST", "/gateway", gateway+"\x00", ""); got.Code != 406 {
		t.Error("uncompressed NUL accepted")
	}
}
