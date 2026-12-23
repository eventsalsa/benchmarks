package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"example.com/treasury-ledger/internal/bootstrap"
	"example.com/treasury-ledger/internal/delivery/httpapi"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	bootstrapCfg, err := bootstrap.LoadServerConfigFromEnv()
	if err != nil {
		log.Fatalf("load backend config: %v", err)
	}
	deliveryCfg, err := httpapi.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("load HTTP config: %v", err)
	}
	app, err := bootstrap.NewServer(ctx, bootstrapCfg, bootstrap.Hooks{})
	if err != nil {
		log.Fatalf("build app: %v", err)
	}
	defer app.Close()

	server, err := httpapi.NewServer(app.Commands(), app.Queries(), deliveryCfg)
	if err != nil {
		log.Fatalf("build HTTP server: %v", err)
	}
	if err := server.Run(ctx); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
