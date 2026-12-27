FROM golang:1.27-alpine AS build
WORKDIR /src
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/stub main.go

FROM alpine:3.23
RUN addgroup -S stub && adduser -S stub -G stub
COPY --from=build /out/stub /app/stub
USER stub
EXPOSE 8090
CMD ["/app/stub"]
