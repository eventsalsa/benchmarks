package bootstrap

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	defaultKEKID        = "kek/local"
	defaultPoolMaxConns = 20
)

// Config carries runtime configuration for the backend process.
type Config struct {
	DatabaseURL           string
	AuthHMACSecret        []byte
	PhoneBlindIndexSecret []byte
	KEKID                 string
	KEKKey                []byte
	PoolMaxConns          int32
}

// ConfigFromEnv loads runtime configuration from environment variables.
func ConfigFromEnv() (Config, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, errors.New("bootstrap: DATABASE_URL is required")
	}
	authSecret := []byte(os.Getenv("AUTH_HMAC_SECRET"))
	if len(authSecret) == 0 {
		return Config{}, errors.New("bootstrap: AUTH_HMAC_SECRET is required")
	}
	blindSecret := []byte(os.Getenv("PHONE_BLIND_INDEX_SECRET"))
	if len(blindSecret) == 0 {
		return Config{}, errors.New("bootstrap: PHONE_BLIND_INDEX_SECRET is required")
	}
	rawKEK := strings.TrimSpace(os.Getenv("KEK_LOCAL_KEY"))
	if rawKEK == "" {
		return Config{}, errors.New("bootstrap: KEK_LOCAL_KEY is required")
	}
	kekKey, err := base64.StdEncoding.DecodeString(rawKEK)
	if err != nil {
		return Config{}, fmt.Errorf("bootstrap: decode KEK_LOCAL_KEY: %w", err)
	}
	kekID := strings.TrimSpace(os.Getenv("KEK_ID"))
	if kekID == "" {
		kekID = defaultKEKID
	}
	maxConns := int32(defaultPoolMaxConns)
	if raw := strings.TrimSpace(os.Getenv("POOL_MAX_CONNS")); raw != "" {
		parsed, parseErr := strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || parsed <= 0 || parsed > math.MaxInt32 {
			return Config{}, fmt.Errorf("bootstrap: invalid POOL_MAX_CONNS %q", raw)
		}
		maxConns = int32(parsed)
	}
	return Config{
		DatabaseURL:           databaseURL,
		AuthHMACSecret:        authSecret,
		PhoneBlindIndexSecret: blindSecret,
		KEKID:                 kekID,
		KEKKey:                kekKey,
		PoolMaxConns:          maxConns,
	}, nil
}
