ARG NODE_VERSION=22
ARG GO_VERSION=1.26.12
ARG NPM_CONFIG_REGISTRY=https://registry.npmmirror.com
ARG GOPROXY=https://goproxy.cn,direct

FROM node:${NODE_VERSION}-alpine AS web
ARG NPM_CONFIG_REGISTRY=https://registry.npmmirror.com
ENV npm_config_registry=${NPM_CONFIG_REGISTRY} \
    npm_config_replace_registry_host=always
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:${GO_VERSION}-alpine AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN rm -rf internal/web/dist \
    && mkdir -p internal/web/dist \
    && cp -r web/dist/. internal/web/dist/ \
    && touch internal/web/dist/.gitkeep

ARG VERSION
RUN VERSION="${VERSION:-$(cat VERSION)}" && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/spool ./cmd/spool

FROM alpine:3.22
LABEL org.opencontainers.image.title="Spool" \
      org.opencontainers.image.description="Intranet Linux operations platform" \
      org.opencontainers.image.source="https://github.com/Hopetree/spool"

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 spool \
    && adduser -S -H -u 10001 -G spool -h /app -s /sbin/nologin spool \
    && mkdir -p /data \
    && chmod 700 /data \
    && chown -R spool:spool /data

WORKDIR /app
COPY --from=build --chown=spool:spool /out/spool /app/spool

ENV SPOOL_DATA_DIR=/data \
    SPOOL_LISTEN=":8080" \
    TZ=Asia/Shanghai

USER spool
EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=15s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/api/v1/version || exit 1

STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/spool"]
CMD ["-config", "/app/config.yaml"]
