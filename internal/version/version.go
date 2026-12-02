// Package version is stamped at build time:
//
//	go build -ldflags "-X github.com/iprodev/LightWarp/internal/version.Version=v1.0.0"
package version

// Version of the binary; "dev" for local builds.
var Version = "dev"
