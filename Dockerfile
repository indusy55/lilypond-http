# syntax=docker/dockerfile:1.7

FROM golang:1.25-bookworm AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/lilypond-http ./cmd/server

FROM debian:bookworm-slim

RUN apt-get update \
	&& apt-get install -y --no-install-recommends \
		ca-certificates \
		fontconfig \
		fonts-dejavu-core \
		fonts-noto-cjk \
		fonts-wqy-zenhei \
		fonts-wqy-microhei \
		fonts-arphic-uming \
		lilypond \
	&& rm -rf /var/lib/apt/lists/*

WORKDIR /app

RUN groupadd --system app \
	&& useradd --system --gid app --home-dir /app --shell /usr/sbin/nologin app \
	&& mkdir -p /app/cache /app/tmp \
	&& chown -R app:app /app

COPY --from=builder /out/lilypond-http /app/lilypond-http

ENV SERVER_PORT=3000 \
	DEVELOPMENT=false \
	LOG_LEVEL=info \
	CACHE_DIR=/app/cache \
	TEMP_DIR=/app/tmp \
	CACHE_CLEANUP_INTERVAL=10m

VOLUME ["/app/cache", "/app/tmp"]

EXPOSE 3000

USER app

ENTRYPOINT ["/app/lilypond-http"]
