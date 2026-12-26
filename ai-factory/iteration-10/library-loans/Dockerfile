FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY bin/migrate /app/migrate
COPY bin/server /app/server
COPY bin/worker /app/worker
ENTRYPOINT ["/app/server"]
