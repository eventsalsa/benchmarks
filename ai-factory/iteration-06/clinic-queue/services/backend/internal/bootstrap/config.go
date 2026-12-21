// Package bootstrap is the composition root wiring persistence, encryption,
// CQRS buses, consumer daemons, and the in-process Watermill broker.
package bootstrap

import "time"

// Config holds runtime configuration for the clinic-queue monolith.
type Config struct {
	DatabaseURL        string
	MaxConns           int32
	KEKID              string
	KEKKey             []byte
	HMACSecret         []byte
	PollInterval       time.Duration
	DispatcherInterval time.Duration
	RebalanceInterval  time.Duration
	HeartbeatInterval  time.Duration
	BatchPause         time.Duration
}

// DefaultConfig returns production-safe defaults for pool sizing and consumer timing.
func DefaultConfig() Config {
	return Config{
		MaxConns:           24,
		KEKID:              "local-dev",
		PollInterval:       50 * time.Millisecond,
		DispatcherInterval: 25 * time.Millisecond,
		RebalanceInterval:  100 * time.Millisecond,
		HeartbeatInterval:  200 * time.Millisecond,
		BatchPause:         5 * time.Millisecond,
	}
}

func (c Config) withDefaults() Config {
	defaults := DefaultConfig()
	if c.MaxConns <= 0 {
		c.MaxConns = defaults.MaxConns
	}
	if c.KEKID == "" {
		c.KEKID = defaults.KEKID
	}
	if c.PollInterval <= 0 {
		c.PollInterval = defaults.PollInterval
	}
	if c.DispatcherInterval <= 0 {
		c.DispatcherInterval = defaults.DispatcherInterval
	}
	if c.RebalanceInterval <= 0 {
		c.RebalanceInterval = defaults.RebalanceInterval
	}
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = defaults.HeartbeatInterval
	}
	if c.BatchPause <= 0 {
		c.BatchPause = defaults.BatchPause
	}
	return c
}
