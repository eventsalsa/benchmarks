package bootstrap

import (
	"fmt"
	"time"

	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	local "eventsalsa.dev/encryption/kek/local"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
)

type cryptoStack struct {
	receptionKeyring     *kek.CachingKeyring
	consultationKeyring  *kek.CachingKeyring
	receptionEnv         *envelope.Envelope
	consultationEnv      *envelope.Envelope
	transitEnv           *envelope.Envelope
	receptionKeyStore    *encryptionpostgres.Store
	consultationKeyStore *encryptionpostgres.Store
}

func newCryptoStack(cfg Config) (*cryptoStack, func(), error) {
	cipher := aesgcm.New()

	receptionRaw := cfg.ReceptionKeyring
	if receptionRaw == nil {
		var err error
		receptionRaw, err = local.NewKeyringFromMap(map[string][]byte{cfg.ReceptionKEKID: cfg.ReceptionMasterKey}, cfg.ReceptionKEKID)
		if err != nil {
			return nil, nil, err
		}
	}
	receptionKeyring, err := kek.NewCachingKeyring(receptionRaw, kek.CacheConfig{TTL: 10 * time.Second, MaxEntries: 1024})
	if err != nil {
		return nil, nil, err
	}

	consultationRaw := cfg.ConsultationKeyring
	if consultationRaw == nil {
		var err error
		consultationRaw, err = local.NewKeyringFromMap(map[string][]byte{cfg.ConsultationKEKID: cfg.ConsultationMasterKey}, cfg.ConsultationKEKID)
		if err != nil {
			receptionKeyring.Close()
			return nil, nil, err
		}
	}
	consultationKeyring, err := kek.NewCachingKeyring(consultationRaw, kek.CacheConfig{TTL: 10 * time.Second, MaxEntries: 1024})
	if err != nil {
		receptionKeyring.Close()
		return nil, nil, err
	}

	transitRaw := cfg.TransitKeyring
	if transitRaw == nil {
		transitKeys := make(map[string][]byte, len(cfg.TransitHistoricalKeys)+1)
		for id, key := range cfg.TransitHistoricalKeys {
			if id == "" || len(key) != 32 {
				receptionKeyring.Close()
				consultationKeyring.Close()
				return nil, nil, fmt.Errorf("historical transit KEK %q must be non-empty with 32 bytes", id)
			}
			if id == cfg.TransitKEKID {
				receptionKeyring.Close()
				consultationKeyring.Close()
				return nil, nil, fmt.Errorf("historical transit KEK %q conflicts with active KEK", id)
			}
			transitKeys[id] = key
		}
		transitKeys[cfg.TransitKEKID] = cfg.TransitMasterKey
		transitRaw, err = local.NewKeyringFromMap(transitKeys, cfg.TransitKEKID)
		if err != nil {
			receptionKeyring.Close()
			consultationKeyring.Close()
			return nil, nil, err
		}
	}

	receptionEnv := envelope.New(receptionKeyring, cipher)
	consultationEnv := envelope.New(consultationKeyring, cipher)
	transitEnv := envelope.New(transitRaw, cipher)

	stack := &cryptoStack{
		receptionKeyring:     receptionKeyring,
		consultationKeyring:  consultationKeyring,
		receptionEnv:         receptionEnv,
		consultationEnv:      consultationEnv,
		transitEnv:           transitEnv,
		receptionKeyStore:    encryptionpostgres.NewStore(receptionEnv, encryptionpostgres.Config{Schema: "reception", Table: "encryption_keys"}),
		consultationKeyStore: encryptionpostgres.NewStore(consultationEnv, encryptionpostgres.Config{Schema: "consultation", Table: "encryption_keys"}),
	}
	cleanup := func() {
		receptionKeyring.Close()
		consultationKeyring.Close()
	}
	return stack, cleanup, nil
}
