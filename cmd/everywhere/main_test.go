// cmd/everywhere/main_test.go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func fakeEverythingServer(t *testing.T, h http.HandlerFunc) (string, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	body := fmt.Sprintf(`host = %q
port = %d
default_limit = 100
timeout = "2s"
`, u.Hostname(), port)
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath, srv
}

func runWithArgs(args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func TestCLI_SearchHappyPath(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 1,
			"results": []map[string]any{{
				"type": "file", "name": "a.pdf", "path": `D:\x`,
			}},
		})
	})
	out, errOut, code := runWithArgs("--config", cfg, "search", "*.pdf")
	if code != 0 {
		t.Fatalf("exit: %d, stderr: %s", code, errOut)
	}
	if !strings.Contains(out, `D:\x\a.pdf`) {
		t.Errorf("stdout: got %q", out)
	}
}

func TestCLI_Count(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 42, "results": []any{},
		})
	})
	out, _, code := runWithArgs("--config", cfg, "count", "*.pdf")
	if code != 0 {
		t.Fatalf("exit: %d", code)
	}
	if strings.TrimSpace(out) != "42" {
		t.Errorf("stdout: got %q, want 42", out)
	}
}

func TestCLI_Status_OK(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "ES-Everything/1.4.1.1024")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 0, "results": []any{},
		})
	})
	out, _, code := runWithArgs("--config", cfg, "status")
	if code != 0 {
		t.Fatalf("exit: %d", code)
	}
	if !strings.Contains(out, "1.4.1.1024") {
		t.Errorf("stdout: got %q", out)
	}
}

func TestCLI_Status_Unreach_Exit4(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	body := `host = "127.0.0.1"
port = 1
timeout = "200ms"
`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := runWithArgs("--config", cfgPath, "status")
	if code != 4 {
		t.Fatalf("exit: got %d, want 4", code)
	}
	if !strings.Contains(errOut, "could not reach Everything") {
		t.Errorf("stderr missing diagnostic: %q", errOut)
	}
	if !strings.Contains(errOut, "Tools → Options → HTTP Server") {
		t.Errorf("stderr missing onboarding hint: %q", errOut)
	}
}

func TestCLI_ConfigMissing_Exit3_WritesTemplate(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "missing", "config.toml")
	_, errOut, code := runWithArgs("--config", cfgPath, "status")
	if code != 3 {
		t.Fatalf("exit: got %d, want 3", code)
	}
	if !strings.Contains(errOut, "created template") {
		t.Errorf("stderr: got %q", errOut)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Errorf("template not written: %v", err)
	}
}

func TestCLI_BadFlag_Exit2(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": 0, "results": []any{}})
	})
	// Flag after the query: caught by the post-parse interleaved-flag check.
	_, _, code := runWithArgs("--config", cfg, "search", "*.pdf", "--sort", "bogus")
	if code != 2 {
		t.Errorf("exit (flag after query): got %d, want 2", code)
	}
}

// TestCLI_BadSort_BeforeQuery_Exit2 covers the real validate() → CodeUsage
// → mapErr path. TestCLI_BadFlag_Exit2 hits the interleaved-flag guard
// before flag parsing, so Query.validate() never sees the bad value
// there.
func TestCLI_BadSort_BeforeQuery_Exit2(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": 0, "results": []any{}})
	})
	_, errOut, code := runWithArgs("--config", cfg, "search", "--sort", "bogus", "*.pdf")
	if code != 2 {
		t.Errorf("exit: got %d, want 2", code)
	}
	if !strings.Contains(errOut, "invalid --sort") {
		t.Errorf("stderr should mention invalid --sort, got: %q", errOut)
	}
}

func TestCLI_ConfigPath(t *testing.T) {
	out, _, code := runWithArgs("--config", "Z:/x/y.toml", "config", "path")
	if code != 0 {
		t.Fatalf("exit: %d", code)
	}
	if strings.TrimSpace(out) != "Z:/x/y.toml" {
		t.Errorf("stdout: got %q", out)
	}
}

func TestCLI_JSON_AlwaysArray(t *testing.T) {
	cfg, _ := fakeEverythingServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": 0, "results": []any{}})
	})
	out, _, code := runWithArgs("--config", cfg, "--json", "search", "nothing")
	if code != 0 {
		t.Fatalf("exit: %d", code)
	}
	var arr []any
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		t.Errorf("not an array: %v\n%s", err, out)
	}
}
