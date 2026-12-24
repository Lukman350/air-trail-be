FROM golang:1.25 AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build optimized binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o air_trail_backend ./cmd/air-trail

# Stage 2: minimal image
FROM alpine:latest

WORKDIR /app
COPY --from=builder /app/air_trail_backend .
COPY --from=builder /app/web ./web

# non-root user
RUN adduser -D appuser
USER appuser

# Needs .env mounted at /app/.env, as deploy.sh does; it is not in the image
CMD ["./air_trail_backend"]
