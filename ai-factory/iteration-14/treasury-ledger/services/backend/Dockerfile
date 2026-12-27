FROM golang:1.27-alpine AS build

WORKDIR /src/services/backend

COPY services/backend/go.mod services/backend/go.sum ./
RUN go mod download

COPY services/backend/ ./

ARG CGO_ENABLED=0
RUN CGO_ENABLED=${CGO_ENABLED} go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && \
    CGO_ENABLED=${CGO_ENABLED} go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker && \
    CGO_ENABLED=${CGO_ENABLED} go build -trimpath -ldflags="-s -w" -o /out/dlq ./cmd/dlq && \
    CGO_ENABLED=${CGO_ENABLED} go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

FROM alpine:3.23 AS runtime

RUN addgroup -S app && adduser -S app -G app

WORKDIR /app
COPY --from=build /out/server /app/server
COPY --from=build /out/worker /app/worker
COPY --from=build /out/dlq /app/dlq
COPY --from=build /out/migrate /app/migrate

USER app
EXPOSE 8080

CMD ["/app/server"]
