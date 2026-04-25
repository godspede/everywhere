// internal/config/config_test.go
package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func TestLoad_Valid(t *testing.T) {
	p := writeTempConfig(t, `
host = "127.0.0.1"
port = 8420
username = "u"
password = "p"
default_limit = 50
timeout = "3s"
`)
	c, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Host != "127.0.0.1" || c.Port != 8420 {
		t.Errorf("host/port: got %s:%d", c.Host, c.Port)
	}
	if c.Username != "u" || c.Password != "p" {
		t.Errorf("auth: got %q/%q", c.Username, c.Password)
	}
	if c.DefaultLimit != 50 {
		t.Errorf("default_limit: got %d", c.DefaultLimit)
	}
	if c.Timeout != 3*time.Second {
		t.Errorf("timeout: got %v", c.Timeout)
	}
}

func TestLoad_AppliesDefaults(t *testing.T) {
	p := writeTempConfig(t, `host = "127.0.0.1"`)
	c, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Port != DefaultPort {
		t.Errorf("port default: got %d, want %d", c.Port, DefaultPort)
	}
	if c.DefaultLimit != DefaultLimit {
		t.Errorf("limit default: got %d, want %d", c.DefaultLimit, DefaultLimit)
	}
	if c.Timeout != DefaultTimeout {
		t.Errorf("timeout default: got %v, want %v", c.Timeout, DefaultTimeout)
	}
}

func TestLoad_MissingWritesTemplate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nope", "config.toml")
	_, err := Load(p)
	if !errors.Is(err, ErrConfigMissing) {
		t.Fatalf("err: got %v, want ErrConfigMissing", err)
	}
	// Template should now exist at the path.
	if _, statErr := os.Stat(p); statErr != nil {
		t.Fatalf("template not written: %v", statErr)
	}
	// It must parse on a second Load.
	c, err := Load(p)
	if err != nil {
		t.Fatalf("second Load on freshly-written template: %v", err)
	}
	if c.Host == "" {
		t.Error("template loaded with empty host")
	}
}

func TestLoad_MalformedTOML(t *testing.T) {
	p := writeTempConfig(t, `host = "127.0.0.1`) // missing close-quote
	if _, err := Load(p); err == nil {
		t.Fatal("expected parse error, got nil")
	}
}

func TestLoad_HostRequired(t *testing.T) {
	p := writeTempConfig(t, `port = 8420`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error for empty host")
	}
}

func TestLoad_PortOutOfRange(t *testing.T) {
	// port = 0 means "use default" because withDefaults runs before validation,
	// so it is NOT an error case. Only negative or >65535 should error.
	cases := []string{
		`host = "x"
port = -1`,
		`host = "x"
port = 70000`,
	}
	for i, body := range cases {
		p := writeTempConfig(t, body)
		if _, err := Load(p); err == nil {
			t.Errorf("case %d: expected port error, got nil", i)
		}
	}
}

func TestLoad_AuthHalfSet(t *testing.T) {
	p := writeTempConfig(t, `
host = "x"
username = "u"
`)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error: username without password")
	}
}

func TestDefaultConfigPath_NonEmpty(t *testing.T) {
	p := DefaultConfigPath()
	if p == "" {
		t.Fatal("DefaultConfigPath empty")
	}
}
