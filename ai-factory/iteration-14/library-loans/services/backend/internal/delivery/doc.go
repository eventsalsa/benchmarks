// Package delivery contains HTTP/REST transport handlers delegating to CQRS buses.
package delivery

//go:generate go tool ogen --target openapi/v1 --package openapi --clean ../../../../contracts/openapi/library-loans/v1/openapi.yaml
