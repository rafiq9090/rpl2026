# Build stage
FROM golang:1.24-alpine AS builder
WORKDIR /app/server
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /app/rpl-server ./cmd/rpl-server

# Runtime stage
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/rpl-server /app/rpl-server
COPY data/ /app/data/

ENV RPL_ENV=production \
    RPL_DB_PATH=/app/data/rpl_2026_27.db \
    RPL_MEDIA_DIR=/app/data/media

EXPOSE 8080
CMD ["/app/rpl-server"]
