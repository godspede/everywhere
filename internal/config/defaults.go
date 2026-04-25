// internal/config/defaults.go
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	DefaultPort    = 80 // matches Everything's HTTP Server default
	DefaultLimit   = 100
	DefaultTimeout = 5 * time.Second
)

// withDefaults fills in zero-valued fields with their defaults.
// Host is intentionally not defaulted: if the user hasn't set it,
// we want to error rather than silently target 127.0.0.1.
func withDefaults(c Config) Config {
	if c.Port == 0 {
		c.Port = DefaultPort
	}
	if c.DefaultLimit == 0 {
		c.DefaultLimit = DefaultLimit
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultTimeout
	}
	return c
}

// DefaultConfigPath returns %APPDATA%\everywhere\config.toml on Windows
// and ~/.config/everywhere/config.toml on Linux/macOS.
func DefaultConfigPath() string {
	if ad := os.Getenv("APPDATA"); ad != "" {
		return filepath.Join(ad, "everywhere", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "everywhere", "config.toml")
}

func writeTemplate(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tpl := fmt.Sprintf(`# everywhere config

# Everything's HTTP server endpoint. Required (no default).
# For a local Everything install, "127.0.0.1" is fine.
# For a remote machine (e.g. over Tailscale), use that machine's hostname.
host = "127.0.0.1"

# Default port for Everything is 80; configure your local Everything to match,
# or change `+"`port`"+` here to whatever you set under
# Tools → Options → HTTP Server.
port = %d

# Optional HTTP Basic Auth, if you set them in Everything's HTTP Server settings.
# Leave empty for no auth.
username = ""
password = ""

# Default cap on result count for `+"`everywhere search`"+`. Override per-call
# with --limit.
default_limit = %d

# Request timeout. Everything is fast; this exists to fail loudly if the
# server is wedged.
timeout = "5s"
`, DefaultPort, DefaultLimit)
	return os.WriteFile(path, []byte(tpl), 0o600)
}
