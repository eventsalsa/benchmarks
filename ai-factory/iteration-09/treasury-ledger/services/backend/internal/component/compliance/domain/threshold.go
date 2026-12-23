package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseThresholds parses per-currency high-value thresholds in minor units.
func ParseThresholds(raw string) (map[string]int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("%w: value is required", ErrInvalidThresholdConfig)
	}
	thresholds := make(map[string]int64)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			return nil, fmt.Errorf("%w: empty threshold entry", ErrInvalidThresholdConfig)
		}
		parts := strings.SplitN(entry, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("%w: entry %q must be CURRENCY:MINOR_UNITS", ErrInvalidThresholdConfig, entry)
		}
		currency := strings.TrimSpace(parts[0])
		if !validCurrency(currency) {
			return nil, fmt.Errorf("%w: currency %q must be three uppercase letters", ErrInvalidThresholdConfig, currency)
		}
		value := strings.TrimSpace(parts[1])
		threshold, err := strconv.ParseInt(value, 10, 64)
		if err != nil || threshold <= 0 {
			return nil, fmt.Errorf("%w: threshold for %s must be a positive integer", ErrInvalidThresholdConfig, currency)
		}
		if _, duplicate := thresholds[currency]; duplicate {
			return nil, fmt.Errorf("%w: duplicate currency %s", ErrInvalidThresholdConfig, currency)
		}
		thresholds[currency] = threshold
	}
	return thresholds, nil
}

// ValidateThresholds verifies a configured per-currency threshold map.
func ValidateThresholds(thresholds map[string]int64) error {
	if len(thresholds) == 0 {
		return fmt.Errorf("%w: at least one currency threshold is required", ErrInvalidThresholdConfig)
	}
	for currency, threshold := range thresholds {
		if !validCurrency(currency) {
			return fmt.Errorf("%w: currency %q must be three uppercase letters", ErrInvalidThresholdConfig, currency)
		}
		if threshold <= 0 {
			return fmt.Errorf("%w: threshold for %s must be positive", ErrInvalidThresholdConfig, currency)
		}
	}
	return nil
}

// HighValueThreshold returns the configured threshold for a currency, when present.
func HighValueThreshold(thresholds map[string]int64, currency string) (int64, bool) {
	threshold, ok := thresholds[currency]
	return threshold, ok
}
