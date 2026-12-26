# Protobuf Contracts

Place versioned `.proto` schemas under `contracts/protos/<ctx>/{commands,queries,events}/v1/`.
Generate Go stubs into `services/backend/internal/component/<ctx>/public/{commands,queries,events}/v1/` using `buf generate` with the module-pinned `protoc-gen-go` tool.
