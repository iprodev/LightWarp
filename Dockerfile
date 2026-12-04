# syntax=docker/dockerfile:1
# The official Go images set GOTOOLCHAIN=local, so the toolchain line in
# go.mod cannot pick the compiler here: the image tag must. GO_VERSION has to
# equal that toolchain line (a test checks it; the release passes it in).
ARG GO_VERSION=1.26.11
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS build
ARG GO_VERSION
RUN go version | grep -q "go${GO_VERSION} " || { echo "expected Go ${GO_VERSION}, got: $(go version)"; exit 1; }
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
