package main

import (
	"context"
	"errors"
	"log/slog"

	"github.com/iprodev/LightWarp/internal/pool"
)

func serveVPN(context.Context, string, *pool.Pool, *slog.Logger) error {
	return errors.New("--vpn-socket is not supported on Windows")
}
