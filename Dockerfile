# Build stage
FROM golang:1.25.4-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o harbor-retention ./cmd

# Final stage
FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 10001 app && \
    adduser -D -u 10001 -G app app

WORKDIR /app

COPY --from=builder /app/harbor-retention .
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

RUN chown -R app:app /app && chmod 755 /app/harbor-retention

USER app

EXPOSE 9090

ENTRYPOINT ["/app/harbor-retention"]