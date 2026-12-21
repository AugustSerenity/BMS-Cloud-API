package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/model"
)

// Настройки доступны только на локальном диагностическом сервере.
func registerRecall(m *http.ServeMux, c *cache.Cache) {
	m.HandleFunc("GET /debug/recall", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, c.Recall())
	})
	m.HandleFunc("POST /debug/recall", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-BMS-Panel") != "1" {
			fail(w, 403, "Требуется запрос из панели")
			return
		}
		var opt *model.RecallOptions
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&opt) != nil || opt == nil || d.Decode(new(any)) != io.EOF {
			fail(w, 400, "Некорректные настройки ответа")
			return
		}
		c.SetRecall(*opt)
		reply(w, 200, opt)
	})
}

func replyRecall(w http.ResponseWriter, intervals []cache.Interval, opt model.RecallOptions) {
	v := map[string][]cache.Interval{"node": intervals}
	var b []byte
	var err error
	if opt.Pretty {
		b, err = json.MarshalIndent(v, "", "  ")
	} else {
		b, err = json.Marshal(v)
	}
	if err != nil {
		fail(w, 500, "JSON encoding failed")
		return
	}
	if !opt.NoLF {
		b = append(b, '\n')
	}
	ct := "application/json"
	if !opt.NoCharset {
		ct += "; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Date", time.Now().UTC().Format(http.TimeFormat))
	if out, ok := w.(*response); ok {
		out.recall = &opt
	}
	w.WriteHeader(200)
	_, _ = w.Write(b)
}

func (w *response) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if !w.head {
		w.size += n
		w.preview = append(w.preview, p[:min(n, maxPreview-len(w.preview))]...)
	}
	if err != nil {
		w.reason = "response write failed"
	}
	return n, err
}

// Сохраняем только диагностические значения. Произвольные заголовки
// могут содержать ключи доступа и идентификаторы сеанса.
func logHeaders(h http.Header) map[string][]string {
	result := make(map[string][]string)
	for k, values := range h {
		switch strings.ToLower(k) {
		case "accept", "accept-encoding", "accept-language", "user-agent", "connection", "content-encoding", "content-type", "content-length", "date", "transfer-encoding", "allow", "cache-control", "vary", "expect":
			result[k] = append([]string(nil), values...)
		default:
			result[k] = []string{"[скрыто]"}
		}
	}
	return result
}
