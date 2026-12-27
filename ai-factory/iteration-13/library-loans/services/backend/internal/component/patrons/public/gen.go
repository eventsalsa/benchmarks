// Package public exposes patrons public contracts, sentinel errors, and integration topics.
package public

//go:generate go -C ../../../.. tool buf generate --template ../../contracts/protos/buf.gen.yaml --path ../../contracts/protos/patrons ../../contracts/protos
