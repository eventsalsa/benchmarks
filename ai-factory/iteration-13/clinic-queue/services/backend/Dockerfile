# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src

COPY services/backend/go.mod services/backend/go.sum ./services/backend/
RUN cd services/backend && go mod download

COPY services/backend/ ./services/backend/
RUN cd services/backend && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/dlq ./cmd/dlq

FROM alpine:3.21 AS runtime
RUN apk add --no-cache ca-certificates wget && \
    addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=builder /out/server /app/server
COPY --from=builder /out/dlq /app/dlq

USER app
EXPOSE 8080
ENTRYPOINT ["/app/server"]
