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

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/bootstrap"
	httpdelivery "github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http"
)

func main() {
	cfg, err := bootstrap.LoadConfig(":18280", 20)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(ctx, cfg, true)
	if err != nil {
		log.Fatalf("bootstrap app: %v", err)
	}
	defer app.Close()

	sec := httpdelivery.NewSecurityHandler([]httpdelivery.TokenRecord{
		{
			Token:   cfg.OperatorToken,
			Subject: "treasury-operator",
			Roles:   []httpdelivery.Role{httpdelivery.RoleTreasuryOperator},
		},
		{
			Token:   cfg.ControllerToken,
			Subject: "finance-controller",
			Roles:   []httpdelivery.Role{httpdelivery.RoleFinanceController},
		},
		{
			Token:   cfg.ComplianceOfficerToken,
			Subject: "compliance-officer",
			Roles:   []httpdelivery.Role{httpdelivery.RoleComplianceOfficer},
		},
		{
			Token:   cfg.AuditorToken,
			Subject: "auditor",
			Roles:   []httpdelivery.Role{httpdelivery.RoleAuditor},
		},
	})

	handler, err := httpdelivery.NewHTTPHandler(
		app.CmdBus,
		app.QueryBus,
		sec,
		cfg.WebhookSecret,
		func(ctx context.Context) error { return app.Pool.Ping(ctx) },
	)
	if err != nil {
		log.Fatalf("build http handler: %v", err)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("http shutdown error: %v", err)
		}
	}()

	log.Printf("treasury-ledger server listening on %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("http server failed: %v", err)
	}
}
