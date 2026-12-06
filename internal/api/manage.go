package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/iprodev/LightWarp/internal/doctor"
	"github.com/iprodev/LightWarp/internal/logbuf"
)

// Manager gives clients such as the LightWarp app full control: accounts,
// the configuration file, diagnostics, logs and restarts. A nil Manager
// leaves these endpoints out.
type Manager interface {
	Info() Info
	Accounts() []Account
	Register(ctx context.Context, n int, license string) ([]Account, error)
	Import(ctx context.Context, data []byte) (ImportResult, error)
	License(ctx context.Context, ref, key string) (Account, error)
	RemoveAccount(ctx context.Context, ref string, unregister bool) error
	Config() (ConfigFile, error)
	// SaveConfig validates and writes the whole file, then reloads it.
	SaveConfig(yaml []byte) (ReloadResult, error)
	// PatchConfig sets dotted keys ("auth.username") in the file, keeping
	// its comments, then validates, writes and reloads it. A nil value
	// removes the key (back to the default).
	PatchConfig(values map[string]any) (ReloadResult, error)
	Doctor(ctx context.Context) []doctor.Result
	Logs(after uint64, limit int) []logbuf.Entry
	// Restart starts the process again (after the response is sent).
	Restart() error
}

// ErrBadRequest marks errors caused by the request (HTTP 400).
var ErrBadRequest = errors.New("bad request")

// ErrNotSupported marks things this host cannot do (HTTP 501).
var ErrNotSupported = errors.New("not supported")

// Info describes the running LightWarp.
type Info struct {
	Version        string    `json:"version"`
	OS             string    `json:"os"`
	Arch           string    `json:"arch"`
	PID            int       `json:"pid"`
	Started        time.Time `json:"started"`
	ConfigPath     string    `json:"config_path"` // "" = built-in defaults
	ConfigWritable bool      `json:"config_writable"`
	DataDir        string    `json:"data_dir"`
	CanRestart     bool      `json:"can_restart"`
	Supervisor     string    `json:"supervisor,omitempty"` // systemd, docker, app
}

// Account is a stored WARP account as the app shows it.
type Account struct {
	Index    int       `json:"index"` // 1-based, as in `lightwarp accounts`
	ID       string    `json:"id"`    // short id
	Type     string    `json:"type,omitempty"`
	WarpPlus bool      `json:"warp_plus"`
	Source   string    `json:"source,omitempty"`
	Tunnel   string    `json:"tunnel"` // wireguard or masque
	IPv4     string    `json:"ipv4,omitempty"`
	IPv6     string    `json:"ipv6,omitempty"`
	Endpoint string    `json:"endpoint,omitempty"`
	Created  time.Time `json:"created,omitempty"`
	State    string    `json:"state"` // ok, disabled, broken
	Error    string    `json:"error,omitempty"`
	Slot     int       `json:"slot,omitempty"` // tunnel that uses it
}

// ImportResult is the answer of an import.
type ImportResult struct {
	Added   []Account `json:"added"`
	Skipped []string  `json:"skipped,omitempty"`
}

// ConfigFile is the configuration as stored on disk.
type ConfigFile struct {
	Path     string `json:"path"` // "" = built-in defaults, nothing to edit
	Writable bool   `json:"writable"`
	YAML     string `json:"yaml"`
	// Values are the settings of the file with defaults filled in, keyed
	// like the YAML (durations as "10m0s"); they apply after a reload or,
	// for some keys, a restart.
	Values map[string]any `json:"values"`
}

const (
	maxImportBytes = 1 << 20
	maxConfigBytes = 256 << 10
)

func (s *Server) routeManager(mux *http.ServeMux) {
	m := s.Manage
	mux.HandleFunc("GET /api/info", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, m.Info())
	}))
	mux.HandleFunc("GET /api/accounts", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, nonNil(m.Accounts()))
	}))
	mux.HandleFunc("POST /api/accounts", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Count   int    `json:"count"`
			License string `json:"license"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if req.Count == 0 {
			req.Count = 1
		}
		if req.Count < 1 || req.Count > 50 {
			writeError(w, badRequest("count must be between 1 and 50"))
			return
		}
		added, err := m.Register(r.Context(), req.Count, req.License)
		resp := map[string]any{"added": nonNil(added)}
		if err != nil {
			resp["error"] = err.Error()
			code := http.StatusConflict
			if len(added) > 0 {
				code = http.StatusOK // some were registered; the error says why the rest were not
			}
			writeJSON(w, code, resp)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}))
	mux.HandleFunc("POST /api/accounts/import", s.auth(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, maxImportBytes+1))
		if err != nil {
			writeError(w, err)
			return
		}
		if len(data) > maxImportBytes {
			writeError(w, badRequest("file too large"))
			return
		}
		res, err := m.Import(r.Context(), data)
		if err != nil {
			writeError(w, err)
			return
		}
		res.Added = nonNil(res.Added)
		writeJSON(w, http.StatusOK, res)
	}))
	mux.HandleFunc("POST /api/accounts/{ref}/license", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Key string `json:"key"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if req.Key == "" {
			writeError(w, badRequest("key is empty"))
			return
		}
		a, err := m.License(r.Context(), r.PathValue("ref"), req.Key)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, a)
	}))
	mux.HandleFunc("DELETE /api/accounts/{ref}", s.auth(func(w http.ResponseWriter, r *http.Request) {
		unregister, _ := strconv.ParseBool(r.URL.Query().Get("unregister"))
		if err := m.RemoveAccount(r.Context(), r.PathValue("ref"), unregister); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
	}))
	mux.HandleFunc("GET /api/config", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		c, err := m.Config()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c)
	}))
	mux.HandleFunc("PUT /api/config", s.auth(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, maxConfigBytes+1))
		if err != nil {
			writeError(w, err)
			return
		}
		if len(data) > maxConfigBytes {
			writeError(w, badRequest("config too large"))
			return
		}
		res, err := m.SaveConfig(data)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))
	mux.HandleFunc("PATCH /api/config", s.auth(func(w http.ResponseWriter, r *http.Request) {
		var values map[string]any
		if err := decodeJSON(r, &values); err != nil {
			writeError(w, err)
			return
		}
		res, err := m.PatchConfig(values)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))
	mux.HandleFunc("GET /api/doctor", s.auth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, nonNil(m.Doctor(r.Context())))
	}))
	mux.HandleFunc("GET /api/logs", s.auth(func(w http.ResponseWriter, r *http.Request) {
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		writeJSON(w, http.StatusOK, nonNil(m.Logs(after, limit)))
	}))
	mux.HandleFunc("POST /api/restart", s.auth(func(w http.ResponseWriter, _ *http.Request) {
		if err := m.Restart(); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]bool{"restarting": true})
	}))
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}

func badRequest(msg string) error { return &codedError{ErrBadRequest, msg} }

type codedError struct {
	kind error
	msg  string
}

func (e *codedError) Error() string { return e.msg }
func (e *codedError) Unwrap() error { return e.kind }

// BadRequest wraps err so the API answers 400.
func BadRequest(err error) error {
	if err == nil {
		return nil
	}
	return &codedError{ErrBadRequest, err.Error()}
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return badRequest("invalid JSON: " + err.Error())
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, ErrorStatus(err), map[string]string{"error": err.Error()})
}

// ErrorStatus is the HTTP status the API answers err with.
func ErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, ErrNotSupported):
		return http.StatusNotImplemented
	}
	return http.StatusConflict
}
