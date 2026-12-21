package handler

import (
	"embed"
	"net/http"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/service"
)

//go:embed ui/*
var assets embed.FS

func mountUI(mux *http.ServeMux, c *cache.Cache) {
	for route, name := range map[string]string{"/{$}": "index.html", "/app.css": "app.css", "/app.js": "app.js"} {
		mux.HandleFunc("GET "+route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
			w.Header().Set("Cache-Control", "no-store")
			http.ServeFileFS(w, r, assets, "ui/"+name)
		})
	}
	// Тестовые запросы проходят через те же обработчики с независимым кешем.
	testCache := cache.New()
	sandbox := New(service.New(testCache))
	testDebug := http.NewServeMux()
	registerDebug(testDebug, testCache)
	mux.Handle("/sandbox/", http.StripPrefix("/sandbox", testDebug))
	mux.Handle("/test/", http.StripPrefix("/test", sandbox))
	// Чтение реального состояния без добавления записей в журнал шлюза.
	live := newAPI(service.New(c))
	live.preview = true
	mux.Handle("GET /live/", http.StripPrefix("/live", live.mux))
}
