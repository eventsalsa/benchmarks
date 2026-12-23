package bootstrap

import (
	"github.com/jackc/pgx/v5/pgxpool"

	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	consprojections "clinicqueue.dev/backend/internal/component/consultation/infra/projections"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	recprojections "clinicqueue.dev/backend/internal/component/reception/infra/projections"
)

func newPersistenceBundles(
	cfg Config,
	pool *pgxpool.Pool,
	crypto *cryptoStack,
) (*recpersistence.Bundle, *conspersistence.Bundle, error) {
	receptionStore, err := recpersistence.NewBundle(recpersistence.Config{
		Pool:               pool,
		Env:                crypto.receptionEnv,
		KeyStore:           crypto.receptionKeyStore,
		HMACKey:            cfg.PatientEmailBidxKey,
		WrapEventStore:     cfg.Hooks.WrapReceptionEventStore,
		DecorateProjection: cfg.Hooks.DecorateReceptionProjection,
		ProjectionFactory:  recprojections.New,
	})
	if err != nil {
		return nil, nil, err
	}
	consultStore, err := conspersistence.NewBundle(conspersistence.Config{
		Pool:               pool,
		Env:                crypto.consultationEnv,
		KeyStore:           crypto.consultationKeyStore,
		WrapEventStore:     cfg.Hooks.WrapConsultationEventStore,
		DecorateProjection: cfg.Hooks.DecorateConsultationProjection,
		ProjectionFactory:  consprojections.New,
	})
	if err != nil {
		return nil, nil, err
	}
	return receptionStore, consultStore, nil
}
