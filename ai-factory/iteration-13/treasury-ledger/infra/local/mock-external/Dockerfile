# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY main.go ./
RUN go mod init mock-external && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/mock-external .

FROM alpine:3.21 AS runtime
RUN adduser -D -H -u 10001 appuser
COPY --from=builder /out/mock-external /app/mock-external
USER appuser
EXPOSE 8090
CMD ["/app/mock-external"]
