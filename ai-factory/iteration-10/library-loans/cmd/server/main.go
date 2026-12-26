package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/watermill"

	"library-loans/internal/bootstrap"
	httpdelivery "library-loans/internal/delivery/http"
)

func main() {
	cfg, err := bootstrap.LoadConfig(20)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	if cfg.APIToken == "" {
		log.Fatal("LENDING_API_TOKEN is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := bootstrap.NewPool(ctx, cfg.DatabaseURL, cfg.MaxConns)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	crypto, err := bootstrap.NewCrypto(cfg.KEKID, cfg.KEKKey, cfg.EmailHMACSecret)
	if err != nil {
		log.Fatalf("init crypto: %v", err)
	}

	app, err := bootstrap.BuildLendingApp(pool, crypto, watermill.NewStdLogger(false, false))
	if err != nil {
		log.Fatalf("build app: %v", err)
	}

	ogenSrv, err := httpdelivery.NewServer(app.CommandBus, app.QueryBus, cfg.APIToken, pool.Ping)
	if err != nil {
		log.Fatalf("build http server: %v", err)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           ogenSrv,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("lending api listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
