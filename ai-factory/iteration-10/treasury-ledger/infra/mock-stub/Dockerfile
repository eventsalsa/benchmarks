FROM golang:1.27.5-alpine AS builder
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 GOOS=linux go build -o /mock-stub main.go

FROM alpine:3.21
COPY --from=builder /mock-stub /usr/local/bin/mock-stub
EXPOSE 18290
ENTRYPOINT ["/usr/local/bin/mock-stub"]
