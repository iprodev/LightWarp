package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/warp"
)

// offlinePool stands in for the pool while LightWarp is not running: no
// tunnels, and the WARP API called directly.
type offlinePool struct {
	cfg   *config.Config
	store *warp.Store
}

func (o *offlinePool) Config() *config.Config { return o.cfg }
func (o *offlinePool) Status() pool.Status    { return pool.Status{} }
func (o *offlinePool) Replace(int) error      { return nil }

func (o *offlinePool) WarpAPI(_ context.Context, fn func(*warp.Client) error) error {
	return fn(warp.NewClient(nil))
}

func (o *offlinePool) RegisterAccount(ctx context.Context, license string) (*warp.Account, error) {
	if license == "" {
		license = o.cfg.Warp.License
	}
	c := warp.NewClient(nil)
	rctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	a, err := c.Register(rctx)
	if err != nil {
		return nil, err
	}
	if license != "" {
		if err := c.ApplyLicense(rctx, a, license); err != nil {
			fmt.Fprintf(os.Stderr, "warning: license not applied to %s: %v\n", a.Short(), err)
		}
	}
	return a, o.store.Add(a)
}

// cmdManage runs one of the app's management requests without the
// engine: what the API under /api/accounts and /api/config does, answered
// as the same JSON on stdout. On failure it prints {"error": "..."} (with
// "added" for a partial registration) and exits 1. The account file is
// locked during changes, so a running engine picks them up safely.
//
//	lightwarp manage info|accounts|config
//	lightwarp manage register N [LICENSE]
//	lightwarp manage import            < file
//	lightwarp manage license REF KEY
//	lightwarp manage remove REF [unregister]
//	lightwarp manage config-save       < yaml
//	lightwarp manage config-patch [JSON]  (or JSON on stdin)
func cmdManage(args []string) error {
	fs, cfgPath := flagSet("manage")
	rest := parse(fs, args)
	if len(rest) == 0 {
		return errors.New("usage: lightwarp manage info|accounts|config|register|import|license|remove|config-save|config-patch [ARGS]")
	}
	out, err := manage(context.Background(), findConfig(*cfgPath), rest[0], rest[1:], os.Stdin)
	if errors.Is(err, errUnknownOp) {
		return err
	}
	if err != nil {
		// The API's error body, with the HTTP status it would answer.
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": err.Error(), "status": api.ErrorStatus(err)})
		return &exitStatus{code: 1}
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

var errUnknownOp = errors.New("unknown manage operation")

// manage answers one operation with what the API's endpoint would.
func manage(ctx context.Context, path, op string, args []string, stdin io.Reader) (any, error) {
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	cfg, loadErr := config.Load(path)
	switch op {
	case "info", "config", "config-save", "config-patch":
		if loadErr != nil {
			// A broken file is still shown, and fixable from the app.
			cfg = config.Default()
		}
	case "accounts", "register", "import", "license", "remove":
		if loadErr != nil {
			return nil, loadErr // the accounts live where the file says
		}
	default:
		return nil, fmt.Errorf("%w %q", errUnknownOp, op)
	}
	store, err := warp.OpenStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	m := &manager{
		pool: &offlinePool{cfg: cfg, store: store}, store: store, path: path,
		load: func(data []byte) (*config.Config, error) {
			c, err := config.Parse(data)
			if err != nil {
				return nil, err
			}
			return c, c.Validate()
		},
		// Nothing runs: the next start reads the file.
		reload: func() (api.ReloadResult, error) { return api.ReloadResult{}, nil },
	}

	switch op {
	case "info":
		info := m.Info()
		info.PID = 0
		return info, nil
	case "accounts":
		return nonNilSlice(m.Accounts()), nil
	case "register":
		n, _ := strconv.Atoi(arg(0))
		if n < 1 || n > 50 {
			n = 1
		}
		// As POST /api/accounts: an error only fails the call when
		// nothing was registered.
		added, err := m.Register(ctx, n, arg(1))
		if err != nil && len(added) == 0 {
			return nil, err
		}
		out := map[string]any{"added": nonNilSlice(added)}
		if err != nil {
			out["error"] = err.Error()
		}
		return out, nil
	case "import":
		data, err := io.ReadAll(io.LimitReader(stdin, 4<<20))
		if err != nil {
			return nil, err
		}
		res, err := m.Import(ctx, data)
		if err != nil {
			return nil, err
		}
		res.Added = nonNilSlice(res.Added)
		return res, nil
	case "license":
		a, err := m.License(ctx, arg(0), arg(1))
		return a, err
	case "remove":
		if err := m.RemoveAccount(ctx, arg(0), arg(1) == "unregister"); err != nil {
			return nil, err
		}
		return map[string]bool{"removed": true}, nil
	case "config":
		c, err := m.Config()
		return c, err
	case "config-save":
		data, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
		if err != nil {
			return nil, err
		}
		r, err := m.SaveConfig(data)
		return r, err
	default: // config-patch: the JSON as an argument or on stdin
		data := []byte(arg(0))
		if len(data) == 0 {
			var err error
			if data, err = io.ReadAll(io.LimitReader(stdin, 1<<20)); err != nil {
				return nil, err
			}
		}
		var values map[string]any
		if err := json.Unmarshal(data, &values); err != nil {
			return nil, api.BadRequest(err)
		}
		r, err := m.PatchConfig(values)
		return r, err
	}
}

func nonNilSlice[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
