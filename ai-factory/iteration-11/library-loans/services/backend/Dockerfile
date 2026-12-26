FROM golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/server ./cmd/server && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/worker ./cmd/worker

FROM alpine:3.21

RUN adduser -D -H -u 10001 appuser
WORKDIR /app

COPY --from=builder /out/server /app/server
COPY --from=builder /out/worker /app/worker

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/server"]
