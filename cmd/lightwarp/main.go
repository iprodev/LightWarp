// Command lightwarp runs a pool of Cloudflare WARP tunnels in one small
// process and exposes them as SOCKS5/HTTP proxies.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/version"
)

const usage = `LightWarp %s - ultra-lightweight Cloudflare WARP SOCKS5/HTTP proxy pool

Usage:
  lightwarp <command> [flags]

Commands:
  run                      start the proxy pool (default when no command is given)
  register [-n N]          register new WARP accounts
  import FILE...           import WireGuard .conf, wgcf-account.toml or accounts.json
  accounts                 list stored accounts
  license REF KEY          apply a WARP+ license key to an account (REF = number or id)
  remove REF [--delete]    remove an account (optionally unregister it at Cloudflare)
  scan                     find the fastest reachable WARP endpoints
  status [-q] [--min-healthy N]
                           show tunnel status (needs a running pool); exits 1
                           when fewer than N (default: all) tunnels are healthy
  test [-q] [--min-healthy N]
                           health-check every tunnel now; same exit codes
  export [list|json]       print proxy URLs
  rotate N | replace N     switch endpoint / account of tunnel N
  config                   print a commented sample configuration
  version                  print the version

Global flags (accepted by every command):
  -c, --config FILE        configuration file (default: $LIGHTWARP_CONFIG,
                           ./config.yaml or /etc/lightwarp/config.yaml)

Run "lightwarp <command> -h" for command flags.
`

func main() {
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "run", "start":
		err = cmdRun(args)
	case "register":
		err = cmdRegister(args)
	case "import":
		err = cmdImport(args)
	case "accounts", "list":
		err = cmdAccounts(args)
	case "license":
		err = cmdLicense(args)
	case "remove", "rm":
		err = cmdRemove(args)
	case "scan":
		err = cmdScan(args)
	case "status":
		err = cmdStatus(args)
	case "test":
		err = cmdTest(args)
	case "export":
		err = cmdExport(args)
	case "rotate", "replace":
		err = cmdSlotAction(cmd, args)
	case "config":
		fmt.Print(config.Sample)
	case "version", "-v", "--version":
		fmt.Println("lightwarp", version.Version)
	case "help", "-h", "--help":
		fmt.Printf(usage, version.Version)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		fmt.Fprintf(os.Stderr, usage, version.Version)
		os.Exit(2)
	}
	var es *exitStatus
	if errors.As(err, &es) {
		if es.msg != "" {
			fmt.Fprintln(os.Stderr, es.msg)
		}
		os.Exit(es.code)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// exitStatus ends the program with code and a plain message (no "error:").
type exitStatus struct {
	code int
	msg  string
}

func (e *exitStatus) Error() string { return e.msg }

// flagSet returns a FlagSet with the shared -c/--config flag.
func flagSet(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	cfg := fs.String("config", "", "configuration file")
	fs.StringVar(cfg, "c", "", "configuration file (shorthand)")
	return fs, cfg
}

// parse allows flags after positional arguments ("remove 3 --delete").
func parse(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for {
		_ = fs.Parse(args)
		rest := fs.Args()
		if len(rest) == 0 {
			return pos
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

func findConfig(path string) string {
	if path != "" {
		return path
	}
	if p := os.Getenv("LIGHTWARP_CONFIG"); p != "" {
		return p
	}
	for _, p := range []string{"config.yaml", "/etc/lightwarp/config.yaml"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func loadConfig(path string) (*config.Config, error) {
	return config.Load(findConfig(path))
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	switch strings.ToLower(level) {
	case "debug":
		l = slog.LevelDebug
	case "warn", "warning":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l}))
}
