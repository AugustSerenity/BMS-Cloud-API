package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/model"
)

func validInterval(s cache.Interval) bool {
	a, e := time.Parse(time.DateTime, s.Start)
	b, f := time.Parse(time.DateTime, s.End)
	return e == nil && f == nil && a.Before(b)
}

func registerJobs(m *http.ServeMux, c *cache.Cache) {
	m.HandleFunc("GET /debug/jobs", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, c.Queue()) })
	m.HandleFunc("POST /debug/jobs", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-BMS-Panel") != "1" {
			fail(w, 403, "Требуется запрос из панели")
			return
		}
		var in struct {
			Kind string `json:"kind"`
			SN   string `json:"sn"`
			ID   uint64 `json:"id"`
			cache.Interval
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil || json.Unmarshal(b, &in) != nil {
			fail(w, 400, "Некорректное задание")
			return
		}
		if in.Kind == "cancel" {
			if !c.Cancel(in.ID) {
				fail(w, 409, "Задание уже завершено или отсутствует")
				return
			}
			w.WriteHeader(204)
			return
		}
		if !c.Known(in.SN) {
			fail(w, 404, "Шлюз ещё не прислал данные")
			return
		}
		switch in.Kind {
		case "archive":
			if !validInterval(in.Interval) {
				fail(w, 400, "Проверьте начало и конец интервала")
				return
			}
		case "probe":
			in.Interval = cache.Interval{}
		default:
			fail(w, 400, "Неизвестный вид задания")
			return
		}
		j, err := c.Create(in.SN, in.Kind, in.Interval)
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		reply(w, 201, j)
	})
}

func (a *API) queueRoutes() {
	c := a.svc.Store
	for path, kind := range map[string]string{"GET /calldata/{sn}": "archive", "GET /downfile/{sn}": "probe"} {
		a.mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if !valid(w, r) {
				return
			}
			sn := r.PathValue("sn")
			if !c.Known(sn) {
				fail(w, 404, "unknown gateway")
				return
			}
			peer := r.RemoteAddr
			if a.preview {
				peer = ""
			}
			if kind == "archive" {
				opt := c.Recall()
				replyRecall(w, c.Poll(sn, kind, peer, opt.FirstOnly), opt)
				return
			}
			reply(w, 200, map[string][]cache.Interval{"node": c.Poll(sn, kind, peer, false)})
		})
	}
	a.mux.HandleFunc("DELETE /calldata/{sn}", func(w http.ResponseWriter, r *http.Request) {
		if !valid(w, r) {
			return
		}
		var req struct {
			Nodes []cache.Interval `json:"node"`
		}
		sn := r.PathValue("sn")
		if !c.Known(sn) || decodeJob(r, &req) != nil || req.Nodes == nil {
			fail(w, 406, "expected node array for known gateway")
			return
		}
		if !c.Complete(sn, r.RemoteAddr, req.Nodes) {
			fail(w, 406, "unknown or unissued interval")
			return
		}
		w.WriteHeader(204)
	})
	a.mux.HandleFunc("PUT /downfile/{sn}", func(w http.ResponseWriter, r *http.Request) {
		if !valid(w, r) {
			return
		}
		sn := r.PathValue("sn")
		var req struct {
			Nodes []struct {
				MD5    string       `json:"md5"`
				Status model.Scalar `json:"status"`
			} `json:"node"`
		}
		if !c.Known(sn) || decodeJob(r, &req) != nil || len(req.Nodes) == 0 {
			fail(w, 406, "expected file status for known gateway")
			return
		}
		reports := []cache.FileStatus{}
		for _, n := range req.Nodes {
			if len(n.MD5) > 128 || len(n.Status) != 1 || n.Status < "0" || n.Status > "2" {
				fail(w, 406, "expected status 0, 1 or 2")
				return
			}
			reports = append(reports, cache.FileStatus{SN: sn, MD5: n.MD5, Status: string(n.Status), At: time.Now(), Peer: r.RemoteAddr})
		}
		c.Report(reports)
		w.WriteHeader(201)
	})
}

func (a *API) measurement(w http.ResponseWriter, r *http.Request) {
	if !valid(w, r) {
		return
	}
	body, err := io.ReadAll(r.Body)
	sn := r.PathValue("sn")
	if err != nil || !utf8.Valid(body) {
		fail(w, 406, "invalid body")
		return
	}
	if err = a.svc.Data(sn, body); err != nil {
		fail(w, 406, err.Error())
		return
	}
	var p struct {
		Time string `json:"logdt"`
	}
	json.Unmarshal(body, &p)
	if out, ok := w.(*response); ok {
		out.measured = p.Time
	}
	if a.svc.Store.Measurement(sn, p.Time, r.RemoteAddr) {
		w.WriteHeader(426)
		return
	}
	w.WriteHeader(201)
}

func decodeJob(r *http.Request, v any) error {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
