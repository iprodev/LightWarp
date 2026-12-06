package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/iprodev/LightWarp/internal/api"
	"github.com/iprodev/LightWarp/internal/config"
	"github.com/iprodev/LightWarp/internal/doctor"
	"github.com/iprodev/LightWarp/internal/logbuf"
	"github.com/iprodev/LightWarp/internal/pool"
	"github.com/iprodev/LightWarp/internal/version"
	"github.com/iprodev/LightWarp/internal/warp"
)

// managedPool is what the manager needs from the pool: the running one
// under `lightwarp run`, or offlinePool when the app manages LightWarp
// while it is off.
type managedPool interface {
	Config() *config.Config
	Status() pool.Status
	RegisterAccount(ctx context.Context, license string) (*warp.Account, error)
	WarpAPI(ctx context.Context, fn func(*warp.Client) error) error
	Replace(slot int) error
}

// manager implements api.Manager for `lightwarp run` (and `lightwarp manage`).
type manager struct {
	pool    managedPool
	store   *warp.Store
	path    string // config file; "" = built-in defaults
	load    func(data []byte) (*config.Config, error)
	reload  func() (api.ReloadResult, error)
	logs    *logbuf.Buffer
	started time.Time
	restart func() error

	saveMu sync.Mutex
}

// supervisor says who restarts LightWarp when it exits.
func supervisor() string {
	switch {
	case os.Getenv("LIGHTWARP_SUPERVISOR") != "":
		return os.Getenv("LIGHTWARP_SUPERVISOR")
	case os.Getenv("INVOCATION_ID") != "":
		return "systemd"
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "docker"
	}
	return ""
}

func (m *manager) Info() api.Info {
	return api.Info{
		Version: version.Version, OS: runtime.GOOS, Arch: runtime.GOARCH, PID: os.Getpid(), Started: m.started,
		ConfigPath: m.path, ConfigWritable: m.path != "" && writable(m.path), DataDir: m.pool.Config().DataDir,
		CanRestart: m.restart != nil, Supervisor: supervisor(),
	}
}

// writable reports whether path can be rewritten in place.
func writable(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

func (m *manager) Accounts() []api.Account {
	slots := map[string]int{}
	for _, s := range m.pool.Status().Slots {
		if s.Account != "" {
			slots[s.Account] = s.Index
		}
	}
	var out []api.Account
	for i, a := range m.store.All() {
		out = append(out, toAPIAccount(a, i+1, slots))
	}
	return out
}

func toAPIAccount(a *warp.Account, index int, slots map[string]int) api.Account {
	out := api.Account{
		Index: index, ID: a.Short(), Type: a.AccountType, WarpPlus: a.WarpPlus, Source: a.Source,
		Tunnel: "wireguard", IPv4: a.AddressV4, IPv6: a.AddressV6, Endpoint: a.Endpoint, Created: a.CreatedAt,
		State: "ok", Slot: slots[a.Short()],
	}
	if a.OnMASQUE() {
		out.Tunnel, out.Endpoint = "masque", a.MasqueEndpoint
	}
	switch err := a.Validate(); {
	case err != nil:
		out.State, out.Error = "broken", err.Error()
	case a.Disabled:
		out.State = "disabled"
	}
	return out
}

func (m *manager) find(ref string) (*warp.Account, int, error) {
	a, i, err := m.store.Find(ref)
	if err != nil {
		return nil, 0, api.BadRequest(err)
	}
	return a, i, nil
}

func (m *manager) Register(ctx context.Context, n int, license string) ([]api.Account, error) {
	var added []api.Account
	for i := 0; i < n; i++ {
		if i > 0 {
			select {
			case <-time.After(m.pool.Config().Warp.RegisterDelay):
			case <-ctx.Done():
				return added, ctx.Err()
			}
		}
		a, err := m.pool.RegisterAccount(ctx, license)
		if errors.Is(err, warp.ErrRateLimited) {
			return added, fmt.Errorf("Cloudflare allows only a few registrations in a row; %d of %d done, try again in a few minutes", i, n)
		}
		if err != nil {
			return added, err
		}
		added = append(added, toAPIAccount(a, len(m.store.All()), nil))
	}
	return added, nil
}

func (m *manager) Import(ctx context.Context, data []byte) (api.ImportResult, error) {
	accs, err := warp.ImportData(ctx, data, warp.NewClient(nil))
	var res api.ImportResult
	var skipped *warp.SkippedError
	switch {
	case errors.As(err, &skipped):
		res.Skipped = skipped.Entries
	case err != nil:
		return res, api.BadRequest(err)
	}
	if err := m.store.Add(accs...); err != nil {
		return res, err
	}
	all := m.store.All()
	for _, a := range accs {
		for i, b := range all {
			if b.PrivateKey == a.PrivateKey {
				res.Added = append(res.Added, toAPIAccount(b, i+1, nil))
			}
		}
	}
	return res, nil
}

func (m *manager) License(ctx context.Context, ref, key string) (api.Account, error) {
	a, i, err := m.find(ref)
	if err != nil {
		return api.Account{}, err
	}
	if err := m.pool.WarpAPI(ctx, func(c *warp.Client) error { return c.ApplyLicense(ctx, a, key) }); err != nil {
		return api.Account{}, err
	}
	if err := m.store.Update(a); err != nil {
		return api.Account{}, err
	}
	return toAPIAccount(a, i, nil), nil
}

func (m *manager) RemoveAccount(ctx context.Context, ref string, unregister bool) error {
	a, _, err := m.find(ref)
	if err != nil {
		return err
	}
	if unregister {
		if err := m.pool.WarpAPI(ctx, func(c *warp.Client) error { return c.Delete(ctx, a) }); err != nil {
			return fmt.Errorf("unregister at Cloudflare: %w", err)
		}
	}
	if err := m.store.Remove(a); err != nil {
		return err
	}
	// A tunnel that used it moves to another account.
	for _, s := range m.pool.Status().Slots {
		if s.Account == a.Short() {
			go func(i int) { _ = m.pool.Replace(i) }(s.Index)
		}
	}
	return nil
}

func (m *manager) Config() (api.ConfigFile, error) {
	if m.path == "" {
		values, err := configValues(config.Default())
		return api.ConfigFile{YAML: config.Sample, Values: values}, err
	}
	b, err := os.ReadFile(m.path)
	if err != nil {
		return api.ConfigFile{}, err
	}
	cfg, err := config.Parse(b)
	if err != nil {
		cfg = m.pool.Config() // the file is broken; show what runs
	}
	values, err := configValues(cfg)
	if err != nil {
		return api.ConfigFile{}, err
	}
	return api.ConfigFile{Path: m.path, Writable: writable(m.path), YAML: string(b), Values: values}, nil
}

// configValues turns cfg into a map keyed like the YAML file.
func configValues(cfg *config.Config) (map[string]any, error) {
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, yaml.Unmarshal(b, &out)
}

var errNoConfigFile = fmt.Errorf("%w: LightWarp runs on built-in defaults; start it with -c FILE to change settings", api.ErrNotSupported)

func (m *manager) SaveConfig(data []byte) (api.ReloadResult, error) {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	return m.saveLocked(data)
}

func (m *manager) saveLocked(data []byte) (api.ReloadResult, error) {
	if m.path == "" {
		return api.ReloadResult{}, errNoConfigFile
	}
	cfg, err := m.load(data)
	if err != nil {
		return api.ReloadResult{}, api.BadRequest(err)
	}
	if err := cfg.CheckExposure(); err != nil {
		return api.ReloadResult{}, api.BadRequest(err)
	}
	if err := writeConfig(m.path, data); err != nil {
		return api.ReloadResult{}, err
	}
	return m.reload()
}

// writeConfig replaces path atomically when its directory is writable and
// rewrites it in place otherwise.
func writeConfig(path string, data []byte) error {
	mode := os.FileMode(0o600)
	st, statErr := os.Stat(path)
	if statErr == nil {
		mode = st.Mode().Perm()
	}
	if tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.yaml"); err == nil {
		defer os.Remove(tmp.Name())
		_, werr := tmp.Write(data)
		if cerr := tmp.Close(); werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Chmod(tmp.Name(), mode)
		}
		if werr == nil && statErr == nil {
			chownLike(tmp.Name(), st) // root editing the service's file keeps it the service's
		}
		if werr == nil {
			return os.Rename(tmp.Name(), path)
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return fmt.Errorf("the config file is read-only for LightWarp: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (m *manager) PatchConfig(values map[string]any) (api.ReloadResult, error) {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	if m.path == "" {
		return api.ReloadResult{}, errNoConfigFile
	}
	data, err := os.ReadFile(m.path)
	if err != nil {
		return api.ReloadResult{}, err
	}
	out, err := patchYAML(data, values)
	if err != nil {
		return api.ReloadResult{}, api.BadRequest(err)
	}
	return m.saveLocked(out)
}

// patchYAML sets dotted keys in a YAML document and keeps its comments. A
// nil value deletes the key. When every key already exists with a value on
// its own line, only those values are replaced in the text, so blank lines
// and comment alignment stay exactly as they were.
func patchYAML(data []byte, values map[string]any) ([]byte, error) {
	if out, ok := patchYAMLText(data, values); ok {
		return out, nil
	}
	return patchYAMLNodes(data, values)
}

// patchYAMLText replaces single-line values in place; ok is false when a key
// is missing, deleted or spans several lines.
func patchYAMLText(data []byte, values map[string]any) ([]byte, bool) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 ||
		doc.Content[0].Kind != yaml.MappingNode || bytes.Contains(data, []byte("\r")) {
		return nil, false
	}
	lines := strings.Split(string(data), "\n")
	type edit struct {
		line       int // 0-based
		start, end int // byte offsets of the old value in the line
		text       string
	}
	var edits []edit
	for k, v := range values {
		if v == nil {
			return nil, false
		}
		key, val := lookupKey(doc.Content[0], strings.Split(k, "."))
		if key == nil || val.Line != key.Line || val.Line < 1 || val.Line > len(lines) {
			return nil, false
		}
		line := lines[val.Line-1]
		start := val.Column - 1
		if start < 0 || start > len(line) || !isASCII(line[:start]) {
			return nil, false
		}
		end, ok := valueEnd(line, start, val)
		if !ok {
			return nil, false
		}
		text, ok := inlineYAML(normalizeJSON(v))
		if !ok {
			return nil, false
		}
		edits = append(edits, edit{val.Line - 1, start, end, text})
	}
	for _, e := range edits {
		line := lines[e.line]
		rest := line[e.end:]
		gap := len(rest) - len(strings.TrimLeft(rest, " \t"))
		if comment := strings.TrimLeft(rest, " \t"); comment != "" {
			// Keep the comment in its column when the new value fits.
			col := e.end + gap
			pad := max(1, col-(e.start+len(e.text)))
			rest = strings.Repeat(" ", pad) + comment
		}
		lines[e.line] = line[:e.start] + e.text + rest
	}
	return []byte(strings.Join(lines, "\n")), true
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// lookupKey finds the key and value nodes of a dotted path.
func lookupKey(m *yaml.Node, path []string) (key, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != path[0] {
			continue
		}
		if len(path) == 1 {
			return m.Content[i], m.Content[i+1]
		}
		if m.Content[i+1].Kind != yaml.MappingNode {
			return nil, nil
		}
		return lookupKey(m.Content[i+1], path[1:])
	}
	return nil, nil
}

// valueEnd finds where the value that starts at start ends on line.
func valueEnd(line string, start int, n *yaml.Node) (int, bool) {
	switch {
	case n.Kind == yaml.ScalarNode && n.Style&yaml.DoubleQuotedStyle != 0:
		for i := start + 1; i < len(line); i++ {
			switch line[i] {
			case '\\':
				i++
			case '"':
				return i + 1, true
			}
		}
		return 0, false
	case n.Kind == yaml.ScalarNode && n.Style&yaml.SingleQuotedStyle != 0:
		for i := start + 1; i < len(line); i++ {
			if line[i] == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					i++
					continue
				}
				return i + 1, true
			}
		}
		return 0, false
	case n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0:
		end := len(line)
		for i := start; i < len(line); i++ {
			if line[i] == '#' && i > start && (line[i-1] == ' ' || line[i-1] == '\t') {
				end = i
				break
			}
		}
		return start + len(strings.TrimRight(line[start:end], " \t")), true
	case (n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode) && n.Style&yaml.FlowStyle != 0:
		depth, quote := 0, byte(0)
		for i := start; i < len(line); i++ {
			c := line[i]
			switch {
			case quote != 0:
				if c == '\\' && quote == '"' {
					i++
				} else if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth--
				if depth == 0 {
					return i + 1, true
				}
			}
		}
	}
	return 0, false
}

// inlineYAML renders v on one line (lists and maps in flow style).
func inlineYAML(v any) (string, bool) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return "", false
	}
	var flow func(*yaml.Node)
	flow = func(n *yaml.Node) {
		if n.Kind == yaml.SequenceNode || n.Kind == yaml.MappingNode {
			n.Style = yaml.FlowStyle
		}
		for _, c := range n.Content {
			flow(c)
		}
	}
	flow(&n)
	b, err := yaml.Marshal(&n)
	if err != nil {
		return "", false
	}
	text := strings.TrimSuffix(string(b), "\n")
	return text, !strings.Contains(text, "\n")
}

// patchYAMLNodes edits the parsed document; comments stay, blank lines do
// not.
func patchYAMLNodes(data []byte, values map[string]any) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("the config file is not a YAML mapping")
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys) // stable output; a parent sorts before its children
	for _, k := range keys {
		path := strings.Split(k, ".")
		for _, p := range path {
			if p == "" {
				return nil, fmt.Errorf("bad key %q", k)
			}
		}
		if values[k] == nil {
			deleteKey(root, path)
			continue
		}
		var val yaml.Node
		if err := val.Encode(normalizeJSON(values[k])); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		if err := setKey(root, path, &val); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), enc.Close()
}

// normalizeJSON turns whole JSON numbers into integers so they are written
// as 8, not 8.0.
func normalizeJSON(v any) any {
	switch x := v.(type) {
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
			return int64(x)
		}
	case []any:
		for i := range x {
			x[i] = normalizeJSON(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = normalizeJSON(x[k])
		}
	}
	return v
}

func setKey(m *yaml.Node, path []string, val *yaml.Node) error {
	for i := 0; i < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.Value != path[0] {
			continue
		}
		if len(path) == 1 {
			val.LineComment, val.HeadComment, val.FootComment = v.LineComment, v.HeadComment, v.FootComment
			if v.Style&yaml.FlowStyle != 0 && (val.Kind == yaml.SequenceNode || val.Kind == yaml.MappingNode) {
				val.Style |= yaml.FlowStyle // [a, b] stays on its line
			}
			if val.Kind != yaml.ScalarNode && val.Style&yaml.FlowStyle == 0 && val.LineComment != "" {
				// A comment after a block list or map would land below it.
				k.LineComment, val.LineComment = val.LineComment, ""
			}
			m.Content[i+1] = val
			return nil
		}
		if v.Kind != yaml.MappingNode {
			if v.Kind == yaml.ScalarNode && (v.Tag == "!!null" || v.Value == "") {
				*v = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", LineComment: v.LineComment}
			} else {
				return fmt.Errorf("%s is not a section", path[0])
			}
		}
		return setKey(v, path[1:], val)
	}
	// Not there yet: append it.
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: path[0]}
	if len(path) == 1 {
		m.Content = append(m.Content, key, val)
		return nil
	}
	child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, key, child)
	return setKey(child, path[1:], val)
}

func deleteKey(m *yaml.Node, path []string) {
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i].Value != path[0] {
			continue
		}
		if len(path) == 1 {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
		if m.Content[i+1].Kind == yaml.MappingNode {
			deleteKey(m.Content[i+1], path[1:])
		}
		return
	}
}

func (m *manager) Doctor(ctx context.Context) []doctor.Result {
	cfg := m.pool.Config()
	o := doctorOptions(cfg, m.path, 6*time.Second, m.store)
	o.ServiceStatus = func(context.Context) (*doctor.Service, error) {
		st := m.pool.Status()
		return &doctor.Service{Healthy: st.Healthy, Count: st.Count, Transport: st.Transport, Uptime: st.Uptime}, nil
	}
	return doctor.Run(ctx, o)
}

func (m *manager) Logs(after uint64, limit int) []logbuf.Entry {
	return m.logs.Since(after, limit)
}

func (m *manager) Restart() error {
	if m.restart == nil {
		return fmt.Errorf("%w: restart LightWarp yourself on this system", api.ErrNotSupported)
	}
	return m.restart()
}
