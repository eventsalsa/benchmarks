// Package httpapi implements thin ogen REST transport handlers over CQRS buses.
package httpapi

//go:generate go tool ogen --target ./oas --package oas --clean ../../../../../contracts/openapi/clinic-queue/v1/openapi.yaml
