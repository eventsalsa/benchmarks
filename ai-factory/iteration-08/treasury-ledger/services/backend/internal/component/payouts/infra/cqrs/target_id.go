package cqrs

import "strings"

// targetID substitutes a non-empty placeholder for blank command identifiers so the
// persistence adapter can load an empty stream and let the domain decision return
// the field-specific validation error.
func targetID(id string) string {
	if strings.TrimSpace(id) == "" {
		return "invalid"
	}
	return id
}
