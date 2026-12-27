# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src/services/backend

COPY services/backend/go.mod services/backend/go.sum ./
RUN go mod download

COPY services/backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dlq ./cmd/dlq
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/goose github.com/pressly/goose/v3/cmd/goose

# Dedicated migration image — run as app_migrator in a separate job/step only.
FROM alpine:3.23 AS migrate
RUN addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder /out/goose /app/goose
COPY services/backend/internal/component /app/components
USER app
ENTRYPOINT ["/app/goose"]

# Serving runtime image — intentionally excludes goose and app_migrator tooling.
FROM alpine:3.23 AS runtime
RUN addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /out/dlq /app/dlq
USER app
EXPOSE 8080
ENTRYPOINT ["/app/server"]
