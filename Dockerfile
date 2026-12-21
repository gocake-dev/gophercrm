# syntax=docker/dockerfile:1

# Stage 1: the React UI (ui/dist).
FROM node:22-alpine AS ui
WORKDIR /ui
COPY ui/package.json ui/package-lock.json ./
RUN npm ci
COPY ui/ ./
RUN npm run build

# Stage 2: the Go binary. The SQLite driver is pure Go, so no C toolchain.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gophercrm ./cmd/cake

# Stage 3: the runtime image, as a user without privileges.
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 gophercrm \
    && adduser -S -u 10001 -G gophercrm -h /app gophercrm \
    && mkdir -p /data \
    && chown gophercrm:gophercrm /data
WORKDIR /app
COPY --from=build /out/gophercrm /app/gophercrm
COPY --from=ui /ui/dist /app/ui/dist

# No secret has a default: SECURITY_SALT, JWT_SECRET and DATABASE_URL must be
# given at run time, or every command refuses to start. /data is a writable
# folder for a SQLite database (DATABASE_URL=sqlite:////data/gophercrm.sqlite).
ENV UI_DIST_DIR=/app/ui/dist \
    PORT=8765
USER gophercrm
EXPOSE 8765
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8765/healthz || exit 1
ENTRYPOINT ["/app/gophercrm"]
CMD ["server", "-H", "0.0.0.0", "-p", "8765"]
