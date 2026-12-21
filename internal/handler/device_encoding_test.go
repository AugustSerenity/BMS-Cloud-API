package handler_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"unicode/utf8"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

func TestDeviceFirmware456(t *testing.T) {
	const packet = "eyJkZXZpY2UiOlt7ImNoYW5uZWwiOjEsImlkIjoxLCJkZXNjIjoiu1x0IiwibmFtZSI6IlBCQVQ2MDAifSx7ImNoYW5uZWwiOjE5MiwiaWQiOjAsImRlc2MiOiIiLCJuYW1lIjoiYnVpbHQtaW4ifSx7ImNoYW5uZWwiOjE5NCwiaWQiOjAsImRlc2MiOiIiLCJuYW1lIjoiQWxhcm1Gb3J3YXJkZXIifV19"
	raw, err := base64.StdEncoding.DecodeString(packet)
	if err != nil {
		t.Fatal(err)
	}
	c := cache.New()
	h := handler.New(service.New(c))
	path := "/device/GW2204080080"
	post := call(h, "POST", path, string(raw), "")
	if post.Code != 201 {
		t.Fatalf("POST %d %s", post.Code, post.Body)
	}
	rec := c.Requests()[0]
	if !rec.Base64 || rec.Body != packet {
		t.Fatal("original request lost")
	}
	want := strings.Replace(string(raw), "\xbb", "\uFFFD", 1)
	for _, bad := range []string{
		strings.Replace(want, "PBAT600", "PB\xbbT600", 1),
		strings.Replace(string(raw), `"id":1`, `"id":"`+"\xbb"+`"`, 1),
		string(raw[:len(raw)-1]),
	} {
		if w := call(h, "POST", path, bad, ""); w.Code != 406 {
			t.Errorf("accepted corrupt data: %q", bad)
		}
	}
	get := call(h, "GET", path, "", "")
	if get.Code != 200 || !utf8.Valid(get.Body.Bytes()) || strings.TrimSpace(get.Body.String()) != want {
		t.Fatalf("GET %d %q", get.Code, get.Body)
	}
}
