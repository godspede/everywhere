// internal/client/client_test.go
package client

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeServer returns an httptest.Server that responds to Everything-style
// requests using the provided handler closure.
func fakeServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, Config) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}
	portStr := u.Port()
	port, _ := strconv.Atoi(portStr)
	return srv, Config{
		Host:    u.Hostname(),
		Port:    port,
		Timeout: 2 * time.Second,
	}
}

func TestSearch_HappyPath(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		// Validate request shape.
		if r.URL.Query().Get("s") != "*.pdf" {
			t.Errorf("s: got %q", r.URL.Query().Get("s"))
		}
		if r.URL.Query().Get("j") != "1" {
			t.Errorf("j: got %q", r.URL.Query().Get("j"))
		}
		if r.URL.Query().Get("path_column") != "1" {
			t.Errorf("path_column not set")
		}
		w.Header().Set("Server", "ES-Everything/1.4.1.1024")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 2,
			"results": []map[string]any{
				{"type": "file", "name": "spec.pdf", "path": `D:\repo\foo`},
				{"type": "file", "name": "notes.pdf", "path": `D:\repo\bar`},
			},
		})
	})
	c := New(cfg)
	res, err := c.Search(context.Background(), Query{Text: "*.pdf", Limit: 100})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("len: got %d, want 2", len(res))
	}
	if res[0].Path != `D:\repo\foo\spec.pdf` {
		t.Errorf("path: got %q", res[0].Path)
	}
}

func TestSearch_WithColumns_ParsesSizeAndDates(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("size_column") != "1" {
			t.Errorf("size_column not requested")
		}
		if r.URL.Query().Get("date_modified_column") != "1" {
			t.Errorf("date_modified_column not requested")
		}
		// 132539328000000000 is 2021-01-01 00:00:00 UTC in Windows FILETIME.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 1,
			"results": []map[string]any{{
				"type":          "file",
				"name":          "a.bin",
				"path":          `D:\x`,
				"size":          "12345",
				"date_modified": "132539328000000000",
			}},
		})
	})
	c := New(cfg)
	res, err := c.Search(context.Background(), Query{
		Text:    "*",
		Columns: []string{"size", "modified"},
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if res[0].Size != 12345 {
		t.Errorf("size: got %d", res[0].Size)
	}
	if res[0].Modified.IsZero() {
		t.Errorf("modified should be parsed, got zero time")
	}
	if res[0].Modified.Year() != 2021 {
		t.Errorf("modified year: got %d, want 2021", res[0].Modified.Year())
	}
}

func TestCount_UsesCountZero(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("count") != "0" {
			t.Errorf("count: got %q, want 0", r.URL.Query().Get("count"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 1247,
			"results":      []any{},
		})
	})
	c := New(cfg)
	n, err := c.Count(context.Background(), Query{Text: "*.pdf"})
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if n != 1247 {
		t.Errorf("count: got %d", n)
	}
}

func TestProbe_OK(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "ES-Everything/1.4.1.1024")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 0, "results": []any{},
		})
	})
	c := New(cfg)
	info, err := c.Probe(context.Background())
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if info.Version != "1.4.1.1024" {
		t.Errorf("version: got %q", info.Version)
	}
}

func TestProbe_ServerHeaderWithoutVersion(t *testing.T) {
	// Real Everything (1.4.x) sends `Server: Everything HTTP Server` —
	// no slash, no version. We should treat that as "no version" rather
	// than echoing the whole header back as the version string.
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "Everything HTTP Server")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 0, "results": []any{},
		})
	})
	c := New(cfg)
	info, err := c.Probe(context.Background())
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if info.Version != "" {
		t.Errorf("version: got %q, want empty when header lacks version suffix", info.Version)
	}
}

func TestSearch_AuthRequired(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "u" || p != "p" {
			w.Header().Set("WWW-Authenticate", `Basic realm="Everything"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"totalResults": 0, "results": []any{},
		})
	})

	// No credentials -> exit 5.
	c := New(cfg)
	_, err := c.Search(context.Background(), Query{Text: "*"})
	var ce *ClientError
	if !errors.As(err, &ce) || ce.Code != CodeAuth {
		t.Fatalf("err: got %v, want CodeAuth", err)
	}

	// With credentials -> success.
	cfg.Username, cfg.Password = "u", "p"
	c = New(cfg)
	if _, err := c.Search(context.Background(), Query{Text: "*"}); err != nil {
		t.Fatalf("authed Search: %v", err)
	}
}

func TestSearch_ConnectRefused(t *testing.T) {
	// Allocate a listener and immediately close it to get a known-dead port.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().(*net.TCPAddr)
	_ = ln.Close()
	cfg := Config{Host: "127.0.0.1", Port: addr.Port, Timeout: 200 * time.Millisecond}
	c := New(cfg)
	_, err = c.Search(context.Background(), Query{Text: "*"})
	var ce *ClientError
	if !errors.As(err, &ce) || ce.Code != CodeUnreach {
		t.Fatalf("err: got %v, want CodeUnreach", err)
	}
}

func TestSearch_GarbageBody_Unexpected(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not Everything</html>"))
	})
	c := New(cfg)
	_, err := c.Search(context.Background(), Query{Text: "*"})
	var ce *ClientError
	if !errors.As(err, &ce) || ce.Code != CodeUnexpected {
		t.Fatalf("err: got %v, want CodeUnexpected", err)
	}
}

func TestSearch_TimeoutBecomesUnreach(t *testing.T) {
	// Server delay (2s) is well above client timeout (100ms) to avoid flakiness.
	_, cfg := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Second)
		_, _ = w.Write([]byte(`{}`))
	})
	cfg.Timeout = 100 * time.Millisecond
	c := New(cfg)
	_, err := c.Search(context.Background(), Query{Text: "*"})
	var ce *ClientError
	if !errors.As(err, &ce) {
		t.Fatalf("not ClientError: %v", err)
	}
	if ce.Code != CodeUnreach {
		t.Fatalf("code: got %d, want %d", ce.Code, CodeUnreach)
	}
}

func TestSearch_FromPrefixIsSent(t *testing.T) {
	_, cfg := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		s := r.URL.Query().Get("s")
		if !strings.Contains(s, `path:"D:\repo"`) {
			t.Errorf("s missing path prefix: %q", s)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": 0, "results": []any{}})
	})
	c := New(cfg)
	if _, err := c.Search(context.Background(), Query{Text: "*", From: `D:\repo`}); err != nil {
		t.Fatalf("Search: %v", err)
	}
}
