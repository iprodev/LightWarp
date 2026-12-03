# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH TARGETVARIANT
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags "-s -w -X github.com/iprodev/LightWarp/internal/version.Version=${VERSION}" \
    -o /out/lightwarp ./cmd/lightwarp

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/lightwarp /usr/local/bin/lightwarp
COPY packaging/docker/config.yaml /etc/lightwarp/config.yaml
VOLUME /data
# 40000 = rotating SOCKS5, 40001+ = per-tunnel SOCKS5, 41000 = rotating HTTP, 9090 = API
EXPOSE 40000-40004 41000 9090
# Healthy while every tunnel passes its health check; override with
# --min-healthy N in your compose file to tolerate a few broken tunnels.
HEALTHCHECK --interval=30s --timeout=10s --start-period=90s --retries=3 \
  CMD ["/usr/local/bin/lightwarp", "status", "-q"]
ENTRYPOINT ["/usr/local/bin/lightwarp"]
CMD ["run"]
