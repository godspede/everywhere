// internal/config/config.go
package config

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is the on-disk configuration for `everywhere`.
type Config struct {
	Host         string        `toml:"host"`
	Port         int           `toml:"port"`
	Username     string        `toml:"username"`
	Password     string        `toml:"password"`
	DefaultLimit int           `toml:"default_limit"`
	Timeout      time.Duration `toml:"timeout"`
}

// ErrConfigMissing is returned when no config file exists at `path`. Load
// will have written a template at that location before returning.
var ErrConfigMissing = errors.New("config missing")

// Load reads a Config from path. If the file does not exist, a template is
// written at path and ErrConfigMissing is wrapped in the returned error so
// the CLI can surface the condition with exit code 3.
func Load(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if werr := writeTemplate(path); werr != nil {
			return Config{}, fmt.Errorf("write template: %w", werr)
		}
		return Config{}, fmt.Errorf("%w: created template at %s — edit it and re-run", ErrConfigMissing, path)
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := toml.Unmarshal(b, &c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	c = withDefaults(c)
	if c.Host == "" {
		return Config{}, errors.New("config.host is empty")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return Config{}, fmt.Errorf("config.port out of range: %d", c.Port)
	}
	if (c.Username == "") != (c.Password == "") {
		return Config{}, errors.New("config: username and password must both be set or both be empty")
	}
	return c, nil
}
