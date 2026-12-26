package bootstrap

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL     string
	NATSURL         string
	HTTPAddr        string
	APIToken        string
	KEKID           string
	KEKKey          []byte
	EmailHMACSecret []byte
	MaxConns        int32
}

func LoadConfig(defaultMaxConns int32) (Config, error) {
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	natsURL := strings.TrimSpace(os.Getenv("NATS_URL"))
	if natsURL == "" {
		natsURL = "nats://127.0.0.1:4222"
	}
	httpAddr := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = ":18380"
	}
	apiToken := strings.TrimSpace(os.Getenv("LENDING_API_TOKEN"))
	kekID := strings.TrimSpace(os.Getenv("LENDING_KEK_ID"))
	if kekID == "" {
		kekID = "local-v1"
	}
	kekB64 := strings.TrimSpace(os.Getenv("LENDING_KEK_BASE64"))
	var kekKey []byte
	if kekB64 != "" {
		var err error
		kekKey, err = base64.StdEncoding.DecodeString(kekB64)
		if err != nil {
			return Config{}, fmt.Errorf("decode LENDING_KEK_BASE64: %w", err)
		}
		if len(kekKey) != 32 {
			return Config{}, fmt.Errorf("LENDING_KEK_BASE64 must decode to 32 bytes, got %d", len(kekKey))
		}
	}
	hmacSecret := []byte(strings.TrimSpace(os.Getenv("LENDING_EMAIL_HMAC_SECRET")))
	maxConns := defaultMaxConns
	if raw := strings.TrimSpace(os.Getenv("PG_MAX_CONNS")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("invalid PG_MAX_CONNS: %q", raw)
		}
		maxConns = int32(n)
	}
	return Config{
		DatabaseURL:     dbURL,
		NATSURL:         natsURL,
		HTTPAddr:        httpAddr,
		APIToken:        apiToken,
		KEKID:           kekID,
		KEKKey:          kekKey,
		EmailHMACSecret: hmacSecret,
		MaxConns:        maxConns,
	}, nil
}
