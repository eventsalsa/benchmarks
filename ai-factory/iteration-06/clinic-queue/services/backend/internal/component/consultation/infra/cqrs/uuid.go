package cqrs

import (
	"strings"
	"uuid"
)

// canonicalUUID parses raw as a UUID and returns its lowercase canonical form.
func canonicalUUID(raw string) (string, bool) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return parsed.String(), true
}
