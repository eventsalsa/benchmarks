package bootstrap

import (
	"encoding/base64"
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL       string
	NATSURL           string
	HTTPAddr          string
	APIAuthToken      string
	ManagerAuthToken  string
	MasterKey         []byte
	BlindIndexHMACKey []byte
}

func LoadConfig() (Config, error) {
	masterKeyB64 := os.Getenv("ENCRYPTION_MASTER_KEY")
	if masterKeyB64 == "" {
		return Config{}, fmt.Errorf("ENCRYPTION_MASTER_KEY is required")
	}
	masterKey, err := base64.StdEncoding.DecodeString(masterKeyB64)
	if err != nil || len(masterKey) != 32 {
		return Config{}, fmt.Errorf("ENCRYPTION_MASTER_KEY must be base64-encoded 32 bytes")
	}

	bidxB64 := os.Getenv("BLIND_INDEX_HMAC_KEY")
	if bidxB64 == "" {
		return Config{}, fmt.Errorf("BLIND_INDEX_HMAC_KEY is required")
	}
	bidxKey, err := base64.StdEncoding.DecodeString(bidxB64)
	if err != nil || len(bidxKey) < 16 {
		return Config{}, fmt.Errorf("BLIND_INDEX_HMAC_KEY must be base64-encoded (>=16 bytes)")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = "nats://127.0.0.1:4222"
	}

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}

	apiToken := os.Getenv("API_AUTH_TOKEN")
	if apiToken == "" {
		return Config{}, fmt.Errorf("API_AUTH_TOKEN is required")
	}

	managerToken := os.Getenv("MANAGER_AUTH_TOKEN")
	if managerToken == "" {
		return Config{}, fmt.Errorf("MANAGER_AUTH_TOKEN is required")
	}

	return Config{
		DatabaseURL:       dbURL,
		NATSURL:           natsURL,
		HTTPAddr:          httpAddr,
		APIAuthToken:      apiToken,
		ManagerAuthToken:  managerToken,
		MasterKey:         masterKey,
		BlindIndexHMACKey: bidxKey,
	}, nil
}
