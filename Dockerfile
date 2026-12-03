FROM golang:1.26-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./

RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux \
    go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /go-iot-analytics .

FROM alpine:3.23

RUN apk add --no-cache ca-certificates \
    && addgroup -S appgroup \
    && adduser -S appuser -G appgroup

WORKDIR /app

COPY --from=builder /go-iot-analytics /app/go-iot-analytics

USER appuser

ENV PORT=8080
ENV REDIS_ADDR=redis:6379
ENV WORKERS=4
ENV QUEUE_SIZE=4096
ENV CACHE_TTL=300

EXPOSE 8080

ENTRYPOINT ["/app/go-iot-analytics"]
