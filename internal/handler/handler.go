package handler

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/model"
	"bms-cloud-api/internal/service"
)

const maxBody = 1 << 20
const maxPreview = 64 << 10

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("Ошибка отправки ответа", "error", err)
	}
}
func fail(w http.ResponseWriter, code int, reason string) {
	if out, ok := w.(*response); ok {
		out.reason = reason
	}
	reply(w, code, map[string]string{"error": reason})
}

type API struct {
	preview bool
	svc     *service.Service
	mux     *http.ServeMux
}

func New(s *service.Service) http.Handler { return newAPI(s) }
func newAPI(s *service.Service) *API {
	a := &API{svc: s, mux: http.NewServeMux()}
	a.mux.HandleFunc("POST /gateway", accept(s.Register))
	a.mux.HandleFunc("GET /gateway/{sn}", a.get(cache.Gateways))
	a.mux.HandleFunc("POST /device/{sn}", acceptDevices(s.Devices))
	a.mux.HandleFunc("GET /device/{sn}", a.get(cache.Devices))
	a.mux.HandleFunc("POST /realdata/{sn}", a.measurement)
	a.mux.HandleFunc("POST /alarmdata/{sn}", accept(s.Alarms))
	a.queueRoutes()
	return a
}

func valid(w http.ResponseWriter, r *http.Request) bool {
	if !service.ValidSN(r.PathValue("sn")) {
		fail(w, 406, "invalid gateway serial number")
		return false
	}
	return true
}

func (a *API) get(kind cache.Kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !valid(w, r) {
			return
		}
		v := a.svc.Store.Latest(kind, r.PathValue("sn"))
		if v == nil {
			fail(w, 404, "no cached record")
			return
		}
		reply(w, 200, v)
	}
}

// На прошивке 4.5.6 встречается одиночный байт 0xBB в device[].desc.
// Допускаем замену только в описаниях, сохраняя исходный пакет в журнале.
func repairDescriptions(body []byte) []byte {
	var packet struct {
		Devices []struct {
			Desc json.RawMessage `json:"desc"`
		} `json:"device"`
	}
	if json.Unmarshal(body, &packet) != nil {
		return body
	}
	// Сверяем число повреждённых байтов во всём пакете и в описаниях.
	// Так исключаем подмену адресов, имён и неизвестных полей.
	bad := len(body) - len(bytes.ToValidUTF8(body, nil))
	for _, d := range packet.Devices {
		if len(d.Desc) > 0 && d.Desc[0] == '"' && !utf8.Valid(d.Desc) {
			bad -= len(d.Desc) - len(bytes.ToValidUTF8(d.Desc, nil))
		}
	}
	if bad != 0 {
		return body
	}
	return bytes.ToValidUTF8(body, []byte("�"))
}

func acceptDevices(store func(string, []byte) error) http.HandlerFunc {
	return receive(store, repairDescriptions)
}

func accept(store func(string, []byte) error) http.HandlerFunc {
	return receive(store, nil)
}

func receive(store func(string, []byte) error, repair func([]byte) []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gateway" && !valid(w, r) {
			return
		}
		body, err := io.ReadAll(r.Body)
		if err == nil && repair != nil && !utf8.Valid(body) {
			body = repair(body)
			if utf8.Valid(body) {
				slog.Warn("Исправлена кодировка device[].desc", "sn", r.PathValue("sn"))
			}
		}
		if err != nil || !utf8.Valid(body) {
			fail(w, 406, "invalid body")
			return
		}
		if err := store(r.PathValue("sn"), body); err != nil {
			fail(w, 406, err.Error())
			return
		}
		w.WriteHeader(201)
	}
}

type response struct {
	preview  []byte
	size     int
	head     bool
	recall   *model.RecallOptions
	measured string
	http.ResponseWriter
	code   int
	reason string
}

func (w *response) WriteHeader(code int) { w.code = code; w.ResponseWriter.WriteHeader(code) }

// Ограничиваем и исходный пакет, и результат распаковки.
func (a *API) ServeHTTP(out http.ResponseWriter, r *http.Request) {
	w := &response{ResponseWriter: out, code: 200, head: r.Method == http.MethodHead}
	rec := model.Request{At: time.Now(), Remote: r.RemoteAddr, Method: r.Method, Path: r.URL.EscapedPath(), ContentType: r.Header.Get("Content-Type"), Encoding: r.Header.Get("Content-Encoding")}
	defer func() {
		rec.RequestHeaders = logHeaders(r.Header)
		if r.Host != "" {
			rec.RequestHeaders["Host"] = []string{r.Host}
		}
		if r.ContentLength > 0 {
			rec.RequestHeaders["Content-Length"] = []string{strconv.FormatInt(r.ContentLength, 10)}
		}
		if len(r.TransferEncoding) > 0 {
			rec.RequestHeaders["Transfer-Encoding"] = r.TransferEncoding
		}
		rec.ResponseHeaders = logHeaders(w.Header())
		rec.ResponseBytes = w.size
		rec.ResponseBody = string(w.preview)
		rec.ResponseTruncated = w.size > len(w.preview)
		rec.Recall = w.recall
		rec.Status = w.code
		rec.Measured = w.measured
		rec.Error = w.reason
		if rec.Error == "" && w.code >= 400 && w.code != 426 {
			rec.Error = http.StatusText(w.code)
		}
		rec.DurationMS = time.Since(rec.At).Milliseconds()
		a.svc.Store.Record(rec)
		slog.Info("Запрос BMS", "peer", rec.Remote, "method", rec.Method, "path", rec.Path, "status", rec.Status, "ms", rec.DurationMS)
	}()
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	rec.Wire = len(raw)
	preview := raw
	if len(preview) > maxPreview {
		preview = preview[:maxPreview]
		rec.Truncated = true
	}
	if !utf8.Valid(preview) || strings.EqualFold(rec.Encoding, "deflate") {
		rec.Base64 = true
		rec.Body = base64.StdEncoding.EncodeToString(preview)
	} else {
		rec.Body = string(preview)
	}
	if err != nil {
		fail(w, 400, "body read error")
		return
	}
	if len(raw) > maxBody {
		fail(w, 413, "request too large")
		return
	}
	switch strings.ToLower(strings.TrimSpace(rec.Encoding)) {
	case "", "identity":
	case "deflate":
		z, err := zlib.NewReader(bytes.NewReader(raw))
		if err != nil {
			z = flate.NewReader(bytes.NewReader(raw))
		}
		defer z.Close()
		raw, err = io.ReadAll(io.LimitReader(z, maxBody+1))
		if len(raw) > maxBody {
			fail(w, 413, "decoded request too large")
			return
		}
		if err != nil {
			fail(w, 406, "invalid deflate")
			return
		}
		// Шлюз может включать завершающий NUL в сжатую строку JSON.
		// Остальные байты и проверку структуры оставляем без изменений.
		if len(raw) > 1 && raw[len(raw)-1] == 0 {
			raw = raw[:len(raw)-1]
			rec.TrailingNUL = true
		}
		rec.Decoded = string(raw[:min(len(raw), maxPreview)])
		rec.DecodedTruncated = len(raw) > maxPreview

	default:
		fail(w, 415, "unsupported encoding")
		return
	}
	if strings.Contains(strings.ToLower(rec.ContentType), "xml") {
		fail(w, 415, "use JSON")
		return
	}
	rec.Plain = len(raw)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	a.mux.ServeHTTP(w, r)
}

// Debug подключается только к отдельному серверу на loopback.
func Debug(c *cache.Cache) http.Handler {
	mux := http.NewServeMux()
	registerDebug(mux, c)
	mountUI(mux, c)
	return mux
}

func registerDebug(mux *http.ServeMux, c *cache.Cache) {
	registerJobs(mux, c)
	registerRecall(mux, c)
	for _, kind := range []cache.Kind{cache.Gateways, cache.Devices, cache.RealData, cache.Alarms} {
		mux.HandleFunc("GET /debug/"+string(kind), func(w http.ResponseWriter, r *http.Request) { reply(w, 200, c.Snapshot(kind)) })
	}
	mux.HandleFunc("GET /debug/requests", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, c.Requests()) })
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
}
