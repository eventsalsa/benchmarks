// Package rest hosts OpenAPI + ogen HTTP delivery adapters delegating to CQRS buses.
//
//go:generate go tool ogen --target gen --package gen --clean ../../../../../../contracts/openapi/clinic/v1/openapi.yaml
package rest
