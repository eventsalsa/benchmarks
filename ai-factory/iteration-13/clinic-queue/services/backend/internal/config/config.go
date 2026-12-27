package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr            = ":8080"
	defaultLogLevel            = "info"
	defaultKeyCacheTTL         = 5 * time.Second
	defaultKeyCacheMaxEntries  = 1024
	defaultPatientSnapEvery    = 25
	defaultQueueSnapEvery      = 50
	defaultCredentialSnapEvery = 10
	defaultConsultSnapEvery    = 25
	redactedValue              = "[REDACTED]"
	aes256KeyBytes             = 32
	minSecretKeyBytes          = 16
)

// Validation errors for runtime configuration.
var (
	ErrMissingDatabaseURL                = errors.New("config: DATABASE_URL is required")
	ErrMissingDatabaseROURL              = errors.New("config: DATABASE_RO_URL is required")
	ErrMissingReceptionWorkerDatabaseURL = errors.New("config: RECEPTION_WORKER_DATABASE_URL is required")
	ErrMissingConsultWorkerDatabaseURL   = errors.New("config: CONSULTATIONS_WORKER_DATABASE_URL is required")
	ErrMissingNATSURL                    = errors.New("config: NATS_URL is required")
	ErrInvalidLogLevel                   = errors.New("config: LOG_LEVEL must be one of debug, info, warn, error")
	ErrMissingKEKRing                    = errors.New("config: KEK_RING_JSON is required")
	ErrInvalidKEKRing                    = errors.New("config: KEK_RING_JSON must be a JSON object of id->base64(32-byte key)")
	ErrMissingKEKCurrentID               = errors.New("config: KEK_CURRENT_ID is required")
	ErrKEKCurrentIDNotInRing             = errors.New("config: KEK_CURRENT_ID must exist in KEK_RING_JSON")
	ErrMissingBlindIndexKey              = errors.New("config: BLIND_INDEX_HMAC_KEY is required")
	ErrInvalidBlindIndexKey              = errors.New("config: BLIND_INDEX_HMAC_KEY must be valid base64 with at least 16 bytes")
	ErrMissingKioskPepper                = errors.New("config: KIOSK_CREDENTIAL_PEPPER is required")
	ErrInvalidKioskPepper                = errors.New("config: KIOSK_CREDENTIAL_PEPPER must be valid base64 with at least 16 bytes")
	ErrMissingAuthPublicKey              = errors.New("config: AUTH_PUBLIC_KEY_PEM is required")
	ErrMissingAuthIssuer                 = errors.New("config: AUTH_ISSUER is required")
	ErrMissingAuthAudience               = errors.New("config: AUTH_AUDIENCE is required")
	ErrInvalidPositiveInt                = errors.New("config: must be a positive integer")
	ErrInvalidCacheTTL                   = errors.New("config: KEY_CACHE_TTL must be a positive duration <= 5s")
	ErrInvalidSnapshotCadence            = errors.New("config: snapshot cadence must be a positive integer")
	ErrInvalidDLQSchema                  = errors.New("config: DLQ_SCHEMA must be reception or consultations")
)

// Secret wraps a sensitive string so formatting and structured logging always emit [REDACTED].
type Secret string

// Value returns the underlying plaintext secret value.
func (s Secret) Value() string { return string(s) }

// String always redacts the secret.
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redactedValue
}

// GoString always redacts the secret.
func (s Secret) GoString() string { return fmt.Sprintf("%q", s.String()) }

// LogValue always redacts the secret in slog output.
func (s Secret) LogValue() slog.Value { return slog.StringValue(s.String()) }

// KEKRing holds decoded envelope KEK material with redacted formatting.
type KEKRing struct {
	CurrentID string
	Keys      map[string][]byte
}

// String redacts all key material.
func (k KEKRing) String() string {
	return fmt.Sprintf("KEKRing{CurrentID:%q, Count:%d}", k.CurrentID, len(k.Keys))
}

// GoString redacts all key material.
func (k KEKRing) GoString() string { return k.String() }

// LogValue redacts all key material in slog output.
func (k KEKRing) LogValue() slog.Value {
	return slog.GroupValue(slog.String("current_id", k.CurrentID), slog.Int("count", len(k.Keys)))
}

// ServerConfig holds validated runtime configuration for cmd/server.
type ServerConfig struct {
	HTTPAddr                       string
	LogLevel                       slog.Level
	DatabaseURL                    Secret
	DatabaseROURL                  Secret
	ReceptionWorkerDatabaseURL     Secret
	ConsultationsWorkerDatabaseURL Secret
	MigrationsDatabaseURL          Secret
	NATSURL                        Secret
	KEKRing                        KEKRing
	BlindIndexHMACKey              Secret
	KioskCredentialPepper          Secret
	AuthPublicKeyPEM               string
	AuthIssuer                     string
	AuthAudience                   string
	KeyCacheTTL                    time.Duration
	KeyCacheMaxEntries             int
	ReceptionPatientSnapshotEvery  int
	ReceptionQueueSnapshotEvery    int
	ReceptionCredentialSnapEvery   int
	ConsultationsPatientSnapEvery  int
	ConsultationsConsultSnapEvery  int
	RunMigrationsOnStartup         bool
}

// DLQConfig holds validated runtime configuration for cmd/dlq.
type DLQConfig struct {
	LogLevel     slog.Level
	DatabaseURL  Secret
	NATSURL      Secret
	EntriesTable string
	ArchiveTable string
	Schema       string
}

// LoadServer reads and validates ServerConfig from process environment variables.
func LoadServer() (ServerConfig, error) {
	return LoadServerFrom(os.LookupEnv)
}

// LoadServerFrom reads and validates ServerConfig using lookup.
func LoadServerFrom(lookup func(string) (string, bool)) (ServerConfig, error) {
	httpAddr := defaultHTTPAddr
	if v := trimLookup(lookup, "HTTP_ADDR"); v != "" {
		httpAddr = v
	}

	var errs []error
	logLevel, err := parseLogLevel(lookup)
	if err != nil {
		errs = append(errs, err)
	}

	dbURL := requireSecret(lookup, "DATABASE_URL", ErrMissingDatabaseURL, &errs)
	dbROURL := requireSecret(lookup, "DATABASE_RO_URL", ErrMissingDatabaseROURL, &errs)
	recWorkerURL := requireSecret(lookup, "RECEPTION_WORKER_DATABASE_URL", ErrMissingReceptionWorkerDatabaseURL, &errs)
	conWorkerURL := requireSecret(lookup, "CONSULTATIONS_WORKER_DATABASE_URL", ErrMissingConsultWorkerDatabaseURL, &errs)
	migrationsURL := Secret(trimLookup(lookup, "MIGRATIONS_DATABASE_URL"))
	natsURL := requireSecret(lookup, "NATS_URL", ErrMissingNATSURL, &errs)

	kekRing, err := parseKEKRing(lookup)
	if err != nil {
		errs = append(errs, err)
	}

	bidxKey, err := parseBase64Secret(lookup, "BLIND_INDEX_HMAC_KEY", ErrMissingBlindIndexKey, ErrInvalidBlindIndexKey)
	if err != nil {
		errs = append(errs, err)
	}

	kioskPepper, err := parseBase64Secret(lookup, "KIOSK_CREDENTIAL_PEPPER", ErrMissingKioskPepper, ErrInvalidKioskPepper)
	if err != nil {
		errs = append(errs, err)
	}

	authPubPEM := trimLookup(lookup, "AUTH_PUBLIC_KEY_PEM")
	if authPubPEM == "" {
		errs = append(errs, ErrMissingAuthPublicKey)
	}
	authIssuer := trimLookup(lookup, "AUTH_ISSUER")
	if authIssuer == "" {
		errs = append(errs, ErrMissingAuthIssuer)
	}
	authAudience := trimLookup(lookup, "AUTH_AUDIENCE")
	if authAudience == "" {
		errs = append(errs, ErrMissingAuthAudience)
	}

	cacheTTL := defaultKeyCacheTTL
	if raw := trimLookup(lookup, "KEY_CACHE_TTL"); raw != "" {
		d, parseErr := time.ParseDuration(raw)
		if parseErr != nil || d <= 0 || d > 5*time.Second {
			errs = append(errs, fmt.Errorf("%w: %q", ErrInvalidCacheTTL, raw))
		} else {
			cacheTTL = d
		}
	}

	cacheMax := parseOptionalPositiveInt(lookup, "KEY_CACHE_MAX_ENTRIES", defaultKeyCacheMaxEntries, ErrInvalidPositiveInt, &errs)
	pSnap := parseOptionalPositiveInt(lookup, "RECEPTION_PATIENT_SNAPSHOT_EVERY", defaultPatientSnapEvery, ErrInvalidSnapshotCadence, &errs)
	qSnap := parseOptionalPositiveInt(lookup, "RECEPTION_QUEUE_SNAPSHOT_EVERY", defaultQueueSnapEvery, ErrInvalidSnapshotCadence, &errs)
	cSnap := parseOptionalPositiveInt(lookup, "RECEPTION_CREDENTIAL_SNAPSHOT_EVERY", defaultCredentialSnapEvery, ErrInvalidSnapshotCadence, &errs)
	cpSnap := parseOptionalPositiveInt(lookup, "CONSULTATIONS_PATIENT_SNAPSHOT_EVERY", defaultConsultSnapEvery, ErrInvalidSnapshotCadence, &errs)
	ccSnap := parseOptionalPositiveInt(lookup, "CONSULTATIONS_CONSULTATION_SNAPSHOT_EVERY", defaultConsultSnapEvery, ErrInvalidSnapshotCadence, &errs)

	runMig := strings.EqualFold(trimLookup(lookup, "RUN_MIGRATIONS"), "true")

	if len(errs) > 0 {
		return ServerConfig{}, errors.Join(errs...)
	}

	return ServerConfig{
		HTTPAddr:                       httpAddr,
		LogLevel:                       logLevel,
		DatabaseURL:                    dbURL,
		DatabaseROURL:                  dbROURL,
		ReceptionWorkerDatabaseURL:     recWorkerURL,
		ConsultationsWorkerDatabaseURL: conWorkerURL,
		MigrationsDatabaseURL:          migrationsURL,
		NATSURL:                        natsURL,
		KEKRing:                        kekRing,
		BlindIndexHMACKey:              Secret(bidxKey),
		KioskCredentialPepper:          Secret(kioskPepper),
		AuthPublicKeyPEM:               authPubPEM,
		AuthIssuer:                     authIssuer,
		AuthAudience:                   authAudience,
		KeyCacheTTL:                    cacheTTL,
		KeyCacheMaxEntries:             cacheMax,
		ReceptionPatientSnapshotEvery:  pSnap,
		ReceptionQueueSnapshotEvery:    qSnap,
		ReceptionCredentialSnapEvery:   cSnap,
		ConsultationsPatientSnapEvery:  cpSnap,
		ConsultationsConsultSnapEvery:  ccSnap,
		RunMigrationsOnStartup:         runMig,
	}, nil
}

// LoadDLQ reads and validates DLQConfig from process environment variables.
func LoadDLQ() (DLQConfig, error) {
	return LoadDLQFrom(os.LookupEnv)
}

// LoadDLQFrom reads and validates DLQConfig using lookup.
func LoadDLQFrom(lookup func(string) (string, bool)) (DLQConfig, error) {
	var errs []error
	logLevel, err := parseLogLevel(lookup)
	if err != nil {
		errs = append(errs, err)
	}

	dbURL := requireSecret(lookup, "DATABASE_URL", ErrMissingDatabaseURL, &errs)
	natsURL := Secret(trimLookup(lookup, "NATS_URL"))
	schema := trimLookup(lookup, "DLQ_SCHEMA")
	if schema == "" {
		schema = "reception"
	}
	if schema != "reception" && schema != "consultations" {
		errs = append(errs, fmt.Errorf("%w: %q", ErrInvalidDLQSchema, schema))
	}

	entriesTable := trimLookup(lookup, "DLQ_ENTRIES_TABLE")
	if entriesTable == "" {
		entriesTable = schema + ".dlq_entries"
	}
	archiveTable := trimLookup(lookup, "DLQ_ARCHIVE_TABLE")
	if archiveTable == "" {
		archiveTable = schema + ".dlq_archive"
	}

	if len(errs) > 0 {
		return DLQConfig{}, errors.Join(errs...)
	}

	return DLQConfig{
		LogLevel:     logLevel,
		DatabaseURL:  dbURL,
		NATSURL:      natsURL,
		EntriesTable: entriesTable,
		ArchiveTable: archiveTable,
		Schema:       schema,
	}, nil
}

// String redacts secret connection strings and key material.
func (c ServerConfig) String() string {
	return fmt.Sprintf(
		"ServerConfig{HTTPAddr:%q, LogLevel:%s, DatabaseURL:%q, DatabaseROURL:%q, ReceptionWorker:%q, ConsultationsWorker:%q, NATSURL:%q, KEKRing:%s, BlindIndex:%q, KioskPepper:%q, AuthIssuer:%q, AuthAudience:%q, KeyCacheTTL:%s}",
		c.HTTPAddr, c.LogLevel, c.DatabaseURL, c.DatabaseROURL,
		c.ReceptionWorkerDatabaseURL, c.ConsultationsWorkerDatabaseURL, c.NATSURL,
		c.KEKRing, c.BlindIndexHMACKey, c.KioskCredentialPepper,
		c.AuthIssuer, c.AuthAudience, c.KeyCacheTTL,
	)
}

// LogValue emits structured attributes with all secrets redacted.
func (c ServerConfig) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("http_addr", c.HTTPAddr),
		slog.String("log_level", c.LogLevel.String()),
		slog.String("database_url", c.DatabaseURL.String()),
		slog.String("database_ro_url", c.DatabaseROURL.String()),
		slog.String("reception_worker_url", c.ReceptionWorkerDatabaseURL.String()),
		slog.String("consultations_worker_url", c.ConsultationsWorkerDatabaseURL.String()),
		slog.String("nats_url", c.NATSURL.String()),
		slog.Any("kek_ring", c.KEKRing),
		slog.String("blind_index_hmac_key", c.BlindIndexHMACKey.String()),
		slog.String("kiosk_credential_pepper", c.KioskCredentialPepper.String()),
		slog.String("auth_issuer", c.AuthIssuer),
		slog.String("auth_audience", c.AuthAudience),
		slog.Duration("key_cache_ttl", c.KeyCacheTTL),
	)
}

// String redacts secret connection strings.
func (c DLQConfig) String() string {
	return fmt.Sprintf(
		"DLQConfig{LogLevel:%s, DatabaseURL:%q, NATSURL:%q, Schema:%q, EntriesTable:%q, ArchiveTable:%q}",
		c.LogLevel, c.DatabaseURL, c.NATSURL, c.Schema, c.EntriesTable, c.ArchiveTable,
	)
}

func requireSecret(lookup func(string) (string, bool), key string, missingErr error, errs *[]error) Secret {
	v := trimLookup(lookup, key)
	if v == "" {
		*errs = append(*errs, missingErr)
		return ""
	}
	return Secret(v)
}

func parseKEKRing(lookup func(string) (string, bool)) (KEKRing, error) {
	raw := trimLookup(lookup, "KEK_RING_JSON")
	cur := trimLookup(lookup, "KEK_CURRENT_ID")
	var errs []error
	if raw == "" {
		errs = append(errs, ErrMissingKEKRing)
	}
	if cur == "" {
		errs = append(errs, ErrMissingKEKCurrentID)
	}
	if len(errs) > 0 {
		return KEKRing{}, errors.Join(errs...)
	}

	var encoded map[string]string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil || len(encoded) == 0 {
		return KEKRing{}, ErrInvalidKEKRing
	}
	keys := make(map[string][]byte, len(encoded))
	for id, b64 := range encoded {
		if strings.TrimSpace(id) == "" {
			return KEKRing{}, ErrInvalidKEKRing
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil || len(decoded) != aes256KeyBytes {
			return KEKRing{}, ErrInvalidKEKRing
		}
		keys[id] = decoded
	}
	if _, ok := keys[cur]; !ok {
		return KEKRing{}, ErrKEKCurrentIDNotInRing
	}
	return KEKRing{CurrentID: cur, Keys: keys}, nil
}

func parseBase64Secret(lookup func(string) (string, bool), key string, missingErr, invalidErr error) (string, error) {
	raw := trimLookup(lookup, key)
	if raw == "" {
		return "", missingErr
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(decoded) < minSecretKeyBytes {
		return "", invalidErr
	}
	return string(decoded), nil
}

func parseOptionalPositiveInt(lookup func(string) (string, bool), key string, def int, invalidErr error, errs *[]error) int {
	raw := trimLookup(lookup, key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		*errs = append(*errs, fmt.Errorf("%s: %w: %q", key, invalidErr, raw))
		return def
	}
	return n
}

func trimLookup(lookup func(string) (string, bool), key string) string {
	v, ok := lookup(key)
	if !ok {
		return ""
	}
	return strings.TrimSpace(v)
}

func parseLogLevel(lookup func(string) (string, bool)) (slog.Level, error) {
	raw := trimLookup(lookup, "LOG_LEVEL")
	if raw == "" {
		raw = defaultLogLevel
	}
	switch strings.ToLower(raw) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("%w: %q", ErrInvalidLogLevel, raw)
	}
}
