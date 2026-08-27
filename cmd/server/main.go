package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/pkgdep/internal/config"
	"github.com/example/pkgdep/internal/httpapi"
	"github.com/example/pkgdep/internal/service"
	"github.com/example/pkgdep/internal/store"
	"github.com/example/pkgdep/internal/web"
)

func main() {
	cfg := config.Load()
	log.Printf("starting pkgdep service on port %d, db=%s", cfg.Port, cfg.DBPath)

	st, err := store.New(cfg.DBPath, cfg.SQLiteMaxConns)
	if err != nil {
		log.Fatalf("failed to open store: %v", err)
	}
	defer st.Close()

	svc := service.NewFromConfig(st, cfg)
	worker := service.NewWorker(svc, cfg.WorkerInterval)
	worker.Start()
	defer worker.Stop()

	api := httpapi.NewServer(svc)

	webHandler, err := web.Handler()
	if err != nil {
		log.Fatalf("failed to load web assets: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/healthz", api)
	mux.Handle("/api/", api)
	mux.Handle("/", webHandler)

	srv := &http.Server{
		Addr:              ":" + itoa(cfg.Port),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
	log.Println("server stopped")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
