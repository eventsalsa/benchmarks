package bootstrap

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill/message"

	shared "clinicqueue.dev/backend/internal/delivery/http/shared"
)

type Config struct {
	DatabaseURL           string
	RequireDatabaseSSL    bool
	PgBouncer             bool
	ReceptionKEKID        string
	ReceptionMasterKey    []byte
	ConsultationKEKID     string
	ConsultationMasterKey []byte
	TransitKEKID          string
	TransitMasterKey      []byte
	TransitHistoricalKeys map[string][]byte
	ReceptionKeyring      kek.Keyring
	ConsultationKeyring   kek.Keyring
	TransitKeyring        kek.Keyring
	PatientEmailBidxKey   []byte
	KioskHMACKey          []byte
	StaffTokens           map[string]shared.Role // raw bearer token -> role
	HTTPAddr              string
	PoolMaxConns          int32
	Hooks                 Hooks
}

type Hooks struct {
	ReceptionCommandMiddleware     command.Middleware
	ConsultationCommandMiddleware  command.Middleware
	WrapReceptionEventStore        func(store.EventStore) store.EventStore
	WrapConsultationEventStore     func(store.EventStore) store.EventStore
	DecorateReceptionProjection    func(readModel string, projection cqrspostgres.Projection) cqrspostgres.Projection
	DecorateConsultationProjection func(readModel string, projection cqrspostgres.Projection) cqrspostgres.Projection
	WrapReactor                    func(name string, r consumer.Reactor) consumer.Reactor
	WrapPublisher                  func(message.Publisher) message.Publisher
	WrapSubscriberHandler          func(topic string, next message.NoPublishHandlerFunc) message.NoPublishHandlerFunc
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		RequireDatabaseSSL: true,
		ReceptionKEKID:     envOr("KEK_RECEPTION_ID", "reception-kek-v1"),
		ConsultationKEKID:  envOr("KEK_CONSULTATION_ID", "consultation-kek-v1"),
		TransitKEKID:       envOr("KEK_TRANSIT_ID", "reception-consultation-transit"),
		HTTPAddr:           envOr("HTTP_ADDR", ":8080"),
		PoolMaxConns:       10,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	var err error
	if raw := os.Getenv("DATABASE_REQUIRE_SSL"); raw != "" {
		cfg.RequireDatabaseSSL, err = strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("DATABASE_REQUIRE_SSL must be boolean: %w", err)
		}
	}
	if raw := os.Getenv("PG_BOUNCER"); raw != "" {
		cfg.PgBouncer, err = strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("PG_BOUNCER must be boolean: %w", err)
		}
	}
	if cfg.ReceptionMasterKey, err = decodeKeyEnv("KEK_RECEPTION_MASTER"); err != nil {
		return Config{}, err
	}
	if cfg.ConsultationMasterKey, err = decodeKeyEnv("KEK_CONSULTATION_MASTER"); err != nil {
		return Config{}, err
	}
	if cfg.TransitMasterKey, err = decodeKeyEnv("KEK_TRANSIT_MASTER"); err != nil {
		return Config{}, err
	}
	if cfg.TransitHistoricalKeys, err = parseTransitHistoricalKeys(os.Getenv("KEK_TRANSIT_HISTORICAL")); err != nil {
		return Config{}, err
	}
	if cfg.PatientEmailBidxKey, err = decodeKeyEnv("PATIENT_EMAIL_BIDX_HMAC_KEY"); err != nil {
		return Config{}, err
	}
	if cfg.KioskHMACKey, err = decodeKeyEnv("KIOSK_CREDENTIAL_HMAC_KEY"); err != nil {
		return Config{}, err
	}
	tokensJSON := os.Getenv("CLINIC_STAFF_TOKENS")
	if tokensJSON == "" {
		return Config{}, fmt.Errorf("CLINIC_STAFF_TOKENS is required")
	}
	var raw map[string]string
	if err := json.Unmarshal([]byte(tokensJSON), &raw); err != nil {
		return Config{}, fmt.Errorf("parse CLINIC_STAFF_TOKENS: %w", err)
	}
	cfg.StaffTokens = make(map[string]shared.Role, len(raw))
	for token, rawRole := range raw {
		role, err := shared.ParseRole(rawRole)
		if err != nil {
			return Config{}, fmt.Errorf("CLINIC_STAFF_TOKENS: %w", err)
		}
		cfg.StaffTokens[token] = role
	}
	return cfg, nil
}

func parseTransitHistoricalKeys(raw string) (map[string][]byte, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var encoded map[string]string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return nil, fmt.Errorf("parse KEK_TRANSIT_HISTORICAL: %w", err)
	}
	keys := make(map[string][]byte, len(encoded))
	for id, value := range encoded {
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("KEK_TRANSIT_HISTORICAL contains empty key id")
		}
		decoded, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return nil, fmt.Errorf("KEK_TRANSIT_HISTORICAL key %q must be base64: %w", id, err)
		}
		if len(decoded) != 32 {
			return nil, fmt.Errorf("KEK_TRANSIT_HISTORICAL key %q must decode to 32 bytes", id)
		}
		keys[id] = decoded
	}
	return keys, nil
}

func validateDatabaseSSL(databaseURL string) error {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return fmt.Errorf("DATABASE_URL must use postgres or postgresql scheme")
	}
	mode := strings.ToLower(parsed.Query().Get("sslmode"))
	switch mode {
	case "require", "verify-ca", "verify-full":
		return nil
	default:
		return fmt.Errorf("DATABASE_URL sslmode must be require, verify-ca, or verify-full")
	}
}

func decodeKeyEnv(name string) ([]byte, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return nil, fmt.Errorf("%s is required", name)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s must be base64: %w", name, err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("%s must decode to 32 bytes", name)
	}
	return key, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
