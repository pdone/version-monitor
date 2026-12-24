FROM --platform=$BUILDPLATFORM node:24-alpine AS client-builder
WORKDIR /app
ARG NPM_REGISTRY=https://registry.npmjs.org/
ENV npm_config_registry=$NPM_REGISTRY
COPY package.json package-lock.json ./
COPY client/package.json ./client/
RUN npm ci
COPY client/ ./client/
RUN npm run build:client

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS server-builder
WORKDIR /app/server
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY \
    CGO_ENABLED=0
ARG TARGETOS
ARG TARGETARCH
ARG TARGETVARIANT
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN case "$TARGETARCH" in \
      arm) export GOARM="${TARGETVARIANT#v}" ;; \
      *) unset GOARM ;; \
    esac; \
    GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/version-monitor .

FROM alpine:3.22 AS runner
RUN apk add --no-cache ca-certificates su-exec \
    && addgroup --system --gid 1001 nodejs \
    && adduser --system --uid 1001 appuser
WORKDIR /app
ENV PORT=3000
COPY --from=server-builder /out/version-monitor ./version-monitor
COPY --from=client-builder /app/client/dist ./client/dist
COPY package.json ./package.json
COPY README.md README.zh.md ./
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 3000
ENTRYPOINT ["/entrypoint.sh"]
CMD ["./version-monitor"]
