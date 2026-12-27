FROM golang:1.27-alpine AS builder

WORKDIR /src/services/backend

COPY services/backend/go.mod services/backend/go.sum ./
RUN go mod download

COPY services/backend/ ./

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/dlq ./cmd/dlq \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/goose github.com/pressly/goose/v3/cmd/goose

FROM alpine:3.21 AS runtime

RUN addgroup -S app && adduser -S -G app app
USER app

WORKDIR /app
COPY --from=builder /out/api /app/api
COPY --from=builder /out/worker /app/worker
COPY --from=builder /out/dlq /app/dlq
COPY --from=builder /out/goose /app/goose
COPY services/backend/internal/component/patrons/infra/migrations /app/migrations/patrons
COPY services/backend/internal/component/catalog/infra/migrations /app/migrations/catalog
COPY services/backend/internal/component/loans/infra/migrations /app/migrations/loans
COPY services/backend/internal/component/fines/infra/migrations /app/migrations/fines
COPY services/backend/internal/component/audit/infra/migrations /app/migrations/audit

ENTRYPOINT ["/app/api"]
