package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bms-cloud-api/internal/cache"
	"bms-cloud-api/internal/handler"
	"bms-cloud-api/internal/service"
)

func server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
}

func run() error {
	addr := flag.String("addr", ":8080", "адрес приёма данных BMS")
	port := flag.Int("debug-port", 8081, "локальный порт диагностики")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	apiLn, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer apiLn.Close()
	debugLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		return err
	}
	defer debugLn.Close()
	c := cache.New()
	api := server(handler.New(service.New(c)))
	debug := server(handler.Debug(c))
	failures := make(chan error, 2)
	go func() { failures <- api.Serve(apiLn) }()
	go func() { failures <- debug.Serve(debugLn) }()
	slog.Info("Стенд BMS запущен", "api", apiLn.Addr(), "ui", "http://"+debugLn.Addr().String()+"/")
	select {
	case <-ctx.Done():
	case err = <-failures:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, srv := range []*http.Server{api, debug} {
		if e := srv.Shutdown(shutdown); e != nil && err == nil {
			err = e
		}
	}
	return err
}
func main() {
	if err := run(); err != nil {
		slog.Error("Остановка сервера", "error", err)
		os.Exit(1)
	}
}
