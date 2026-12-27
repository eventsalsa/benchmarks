# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27.5
FROM golang:${GO_VERSION}-alpine AS builder

WORKDIR /src/services/backend

COPY services/backend/go.mod services/backend/go.sum ./
RUN go mod download

COPY services/backend/ ./

ARG CGO_ENABLED=0
RUN go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && go build -trimpath -ldflags="-s -w" -o /out/dlq ./cmd/dlq \
 && go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.21 AS runtime

RUN apk add --no-cache ca-certificates wget \
 && addgroup -S app \
 && adduser -S -G app app

WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/dlq /app/dlq
COPY --from=builder /out/migrate /app/migrate

USER app

ENTRYPOINT ["/app/api"]
