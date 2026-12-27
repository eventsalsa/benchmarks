package bootstrap_test

import (
	"log/slog"
	"testing"
	"time"

	"go.uber.org/fx"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	"github.com/example/clinic-queue/services/backend/internal/config"
)

func TestModuleValidates(t *testing.T) {
	t.Parallel()

	err := fx.ValidateApp(
		bootstrap.Module(),
		fx.Replace(config.ServerConfig{
			HTTPAddr:                       ":8080",
			LogLevel:                       slog.LevelInfo,
			DatabaseURL:                    "postgres://app_rw:x@localhost:19101/clinic_queue",
			DatabaseROURL:                  "postgres://app_ro:x@localhost:19101/clinic_queue",
			ReceptionWorkerDatabaseURL:     "postgres://rec_w:x@localhost:19101/clinic_queue",
			ConsultationsWorkerDatabaseURL: "postgres://con_w:x@localhost:19101/clinic_queue",
			NATSURL:                        "nats://localhost:19102",
			KeyCacheTTL:                    5 * time.Second,
			KeyCacheMaxEntries:             128,
			ReceptionPatientSnapshotEvery:  25,
			ReceptionQueueSnapshotEvery:    50,
			ReceptionCredentialSnapEvery:   10,
			ConsultationsPatientSnapEvery:  25,
			ConsultationsConsultSnapEvery:  25,
		}),
		fx.Invoke(func(_ *slog.Logger) {}),
		fx.NopLogger,
	)
	if err != nil {
		t.Fatalf("fx.ValidateApp failed: %v", err)
	}
}
