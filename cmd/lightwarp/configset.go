package main

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/iprodev/LightWarp/internal/config"
)

// cmdConfigGet prints one setting of the effective configuration.
func cmdConfigGet(args []string) error {
	fs, cfgPath := flagSet("config get")
	pos := parse(fs, args)
	if len(pos) != 1 {
		return errors.New("usage: lightwarp config get KEY   (e.g. api.token)")
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	v, err := configValue(cfg, pos[0])
	if err != nil {
		return err
	}
	fmt.Println(v)
	return nil
}

// configValue renders the value of a dotted key of cfg as YAML.
func configValue(cfg *config.Config, key string) (string, error) {
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return "", err
	}
	var node any
	if err := yaml.Unmarshal(b, &node); err != nil {
		return "", err
	}
	for _, part := range strings.Split(key, ".") {
		m, ok := node.(map[string]any)
		if !ok {
			return "", fmt.Errorf("unknown key %q", key)
		}
		if node, ok = m[part]; !ok {
			return "", fmt.Errorf("unknown key %q", key)
		}
	}
	switch v := node.(type) {
	case string:
		return v, nil
	case nil:
		return "", nil
	}
	out, err := yaml.Marshal(node)
	return strings.TrimSpace(string(out)), err
}

// cmdConfigSet changes keys in the config file, keeping its comments, and
// validates the result before writing it. A running LightWarp applies it on
// `lightwarp reload` (or systemctl reload lightwarp).
func cmdConfigSet(args []string) error {
	fs, cfgPath := flagSet("config set")
	pos := parse(fs, args)
	if len(pos) == 0 {
		return errors.New("usage: lightwarp config set KEY=VALUE...   (e.g. api.tls=true count=8)")
	}
	path := findConfig(*cfgPath)
	if path == "" {
		return errors.New("no config file found (use -c FILE; `lightwarp config > config.yaml` writes one)")
	}
	values := map[string]any{}
	for _, kv := range pos {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			return fmt.Errorf("%q: expected KEY=VALUE", kv)
		}
		var val any = v // text settings take the value as written
		if v != "" && configKind(k) != reflect.String {
			if err := yaml.Unmarshal([]byte(v), &val); err != nil {
				return fmt.Errorf("%s: %w", k, err)
			}
			if val == nil {
				val = v
			}
		}
		values[k] = val
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := patchYAML(data, values)
	if err != nil {
		return err
	}
	cfg, err := config.Parse(out)
	if err != nil {
		return err
	}
	if err := cfg.CheckExposure(); err != nil {
		return err
	}
	if err := writeConfig(path, out); err != nil {
		return err
	}
	fmt.Printf("%s updated; apply it with: lightwarp reload\n", path)
	return nil
}

// configKind is the Go kind of the setting at a dotted key (Invalid when
// there is none), found through the yaml tags of config.Config.
func configKind(key string) reflect.Kind {
	t := reflect.TypeOf(config.Config{})
	for _, part := range strings.Split(key, ".") {
		if t.Kind() != reflect.Struct {
			return reflect.Invalid
		}
		found := false
		for i := 0; i < t.NumField(); i++ {
			if name, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ","); name == part {
				t, found = t.Field(i).Type, true
				break
			}
		}
		if !found {
			return reflect.Invalid
		}
	}
	return t.Kind()
}
