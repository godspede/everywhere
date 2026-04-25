# everywhere Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the `everywhere` Go CLI + Claude skill described in [docs/superpowers/specs/2026-04-25-everywhere-design.md](../specs/2026-04-25-everywhere-design.md) — a stateless wrapper around voidtools' Everything HTTP server.

**Architecture:** Single Go binary, three internal packages with strict boundaries (`config`, `client`, `output`), and a thin CLI wiring layer in `cmd/everywhere`. Each invocation makes one HTTP call against Everything's `j=1` JSON endpoint. No daemon, no persistent state, no caching.

**Tech Stack:** Go 1.25, `github.com/BurntSushi/toml v1.6.0` (matching ghosthost), stdlib `flag` for CLI parsing, stdlib `net/http` + `net/http/httptest` for testing. Releases via GoReleaser with cosign signing. CI on `windows-latest` and `ubuntu-latest`.

**Repo:** `github.com/godspede/everywhere`, working tree at `D:\repo\everywhere`. Initial commit (the design spec) is already in place on `main`.

---

## File map

Files created in this plan, organized by package responsibility:

```
go.mod, go.sum, .gitignore, .gitattributes, LICENSE
README.md, INSTALL.md, CLAUDE.md
CONTRIBUTING.md, SECURITY.md, CODE_OF_CONDUCT.md
.goreleaser.yaml
.github/workflows/ci.yml
.github/workflows/release.yml

internal/version/version.go              -- Version, Commit (ldflag-injected)

internal/config/config.go                -- Config struct, Load, Save, Merge
internal/config/defaults.go              -- defaults, writeTemplate, DefaultConfigPath
internal/config/config_test.go

internal/client/types.go                 -- Result, ServerInfo, raw response types
internal/client/errors.go                -- ClientError, ErrorCode constants
internal/client/query.go                 -- Query struct, URL builder
internal/client/query_test.go
internal/client/client.go                -- Client, Search/Count/Probe
internal/client/client_test.go           -- httptest-driven tests

internal/output/output.go                -- Paths, Columns, JSON formatters
internal/output/output_test.go

cmd/everywhere/main.go                   -- flag parsing, subcommand dispatch
cmd/everywhere/main_test.go              -- end-to-end smoke tests

skills/everywhere/SKILL.md
```

Each file has one clear responsibility. The `cmd/everywhere/main.go` layer is **wiring only**: it reads config, builds a client, calls a method, formats output, maps errors to exit codes. All business logic lives in `internal/`.

---

## Phase 0 — Repo scaffold

### Task 0.1: Initialize Go module, .gitignore, .gitattributes

**Files:**
- Create: `D:\repo\everywhere\go.mod`
- Create: `D:\repo\everywhere\.gitignore`
- Create: `D:\repo\everywhere\.gitattributes`

- [ ] **Step 1: Create `go.mod`**

```
module github.com/godspede/everywhere

go 1.25.0

require github.com/BurntSushi/toml v1.6.0
```

- [ ] **Step 2: Create `.gitignore`**

```
# Build artifacts
/everywhere
/everywhere.exe
/dist/

# OS junk
.DS_Store
Thumbs.db

# Editor
.idea/
.vscode/
*.swp

# Go test artifacts
*.test
*.out
coverage.txt
```

- [ ] **Step 3: Create `.gitattributes`**

```
* text=auto eol=lf
*.go      text eol=lf
*.md      text eol=lf
*.toml    text eol=lf
*.yml     text eol=lf
*.yaml    text eol=lf
*.bat     text eol=crlf
*.cmd     text eol=crlf
```

- [ ] **Step 4: Run `go mod download` to populate `go.sum`**

```
cd D:\repo\everywhere
go mod download github.com/BurntSushi/toml
```

Expected: `go.sum` is created with one or more lines for `github.com/BurntSushi/toml`.

- [ ] **Step 5: Commit**

```
git add go.mod go.sum .gitignore .gitattributes
git commit -m "chore: initialize Go module and gitignore"
```

---

### Task 0.2: Add LICENSE (MIT)

**Files:**
- Create: `D:\repo\everywhere\LICENSE`

- [ ] **Step 1: Write `LICENSE`**

Copy the exact text from `D:\repo\ghosthost\LICENSE`, replacing the project name with `everywhere` if it appears in the copyright line. Keep the same year and copyright holder (godspede).

If ghosthost's LICENSE is the standard MIT template with a copyright line, use:

```
MIT License

Copyright (c) 2026 godspede

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

- [ ] **Step 2: Commit**

```
git add LICENSE
git commit -m "chore: add MIT LICENSE"
```

---

### Task 0.3: Version package stub

**Files:**
- Create: `D:\repo\everywhere\internal\version\version.go`

- [ ] **Step 1: Create `internal/version/version.go`**

```go
// Package version exposes build identification injected via -ldflags at
// link time. Defaults to "dev" / "" when running from `go run` or an
// unstamped local build.
package version

var (
    // Version is the semver tag of this build, e.g. "v1.2.3". "dev" for
    // unstamped builds.
    Version = "dev"

    // Commit is the short git SHA of this build. Empty for unstamped builds.
    Commit = ""
)

// String returns a human-readable identifier like "v1.2.3 (abc1234)" or
// "dev" if no commit is stamped.
func String() string {
    if Commit == "" {
        return Version
    }
    return Version + " (" + Commit + ")"
}
```

- [ ] **Step 2: Verify it builds**

```
go build ./internal/version/...
```

Expected: no output, exit 0.

- [ ] **Step 3: Commit**

```
git add internal/version/version.go
git commit -m "feat(version): add version package for ldflag-injected build info"
```

---

## Phase 1 — Config package

### Task 1.1: Config struct and defaults

**Files:**
- Create: `D:\repo\everywhere\internal\config\config.go`
- Create: `D:\repo\everywhere\internal\config\defaults.go`

- [ ] **Step 1: Create `internal/config/defaults.go`**

```go
// internal/config/defaults.go
package config

import (
    "fmt"
    "os"
    "path/filepath"
    "time"
)

const (
    DefaultHost    = "127.0.0.1"
    DefaultPort    = 80    // matches Everything's HTTP Server default
    DefaultLimit   = 100
    DefaultTimeout = 5 * time.Second
)

func withDefaults(c Config) Config {
    if c.Host == "" {
        c.Host = DefaultHost
    }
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

# Everything's HTTP server endpoint.
# Default port for Everything is 80; configure your local Everything to match,
# or change `+"`port`"+` here to whatever you set under
# Tools → Options → HTTP Server.
host = %q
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
`, DefaultHost, DefaultPort, DefaultLimit)
    return os.WriteFile(path, []byte(tpl), 0o600)
}
```

- [ ] **Step 2: Create `internal/config/config.go`**

```go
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
```

- [ ] **Step 3: Verify it builds**

```
go build ./internal/config/...
```

Expected: no output, exit 0.

- [ ] **Step 4: Commit**

```
git add internal/config/
git commit -m "feat(config): add Config struct, Load, defaults, and template writer"
```

---

### Task 1.2: Config tests — happy path, malformed TOML, defaults

**Files:**
- Create: `D:\repo\everywhere\internal\config\config_test.go`

- [ ] **Step 1: Write the failing tests**

```go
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
    cases := []string{
        `host = "x"
port = 0`,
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
```

- [ ] **Step 2: Run tests, verify they fail in the expected way**

```
go test ./internal/config/...
```

Expected: most tests pass (since the implementation already exists from Task 1.1). If any fail, fix the test or the implementation. Specifically check that `TestLoad_PortOutOfRange` covers the case where `port = 0` is treated as "default" rather than rejected — the implementation in Task 1.1 applies defaults BEFORE validation, so `port = 0` becomes `port = 80`. This means `port = 0` should NOT error.

Update the test:

```go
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
```

- [ ] **Step 3: Run tests again**

```
go test ./internal/config/...
```

Expected: all pass.

- [ ] **Step 4: Commit**

```
git add internal/config/config_test.go
git commit -m "test(config): add tests for Load, defaults, validation, template write"
```

---

## Phase 2 — Client package

### Task 2.1: Result and ServerInfo types, raw response types

**Files:**
- Create: `D:\repo\everywhere\internal\client\types.go`

- [ ] **Step 1: Create `internal/client/types.go`**

```go
// internal/client/types.go
package client

import "time"

// Result is one match returned from Everything.
type Result struct {
    // Path is the absolute filesystem path. Always populated.
    Path string `json:"path"`

    // Size in bytes. Zero if not requested.
    Size int64 `json:"size,omitempty"`

    // Modified is the file's modification time. Zero if not requested.
    Modified time.Time `json:"modified,omitempty"`

    // Created is the file's creation time. Zero if not requested.
    Created time.Time `json:"created,omitempty"`

    // IsDir is true for directory matches.
    IsDir bool `json:"is_dir,omitempty"`
}

// ServerInfo is the result of probing the HTTP server.
type ServerInfo struct {
    Host    string `json:"host"`
    Port    int    `json:"port"`
    Version string `json:"version,omitempty"` // best-effort, parsed from Server header
}

// rawResponse is Everything's JSON response shape. Values arrive as strings;
// numeric fields are parsed in client.go before being mapped to Result.
type rawResponse struct {
    TotalResults int        `json:"totalResults"`
    Results      []rawEntry `json:"results"`
}

type rawEntry struct {
    Type         string `json:"type"`          // "file" or "folder"
    Name         string `json:"name"`
    Path         string `json:"path"`           // requires path_column=1
    Size         string `json:"size,omitempty"` // requires size_column=1
    DateModified string `json:"date_modified,omitempty"`
    DateCreated  string `json:"date_created,omitempty"`
}
```

- [ ] **Step 2: Verify it builds**

```
go build ./internal/client/...
```

- [ ] **Step 3: Commit**

```
git add internal/client/types.go
git commit -m "feat(client): add Result, ServerInfo, and raw response types"
```

---

### Task 2.2: ClientError with exit-code mapping

**Files:**
- Create: `D:\repo\everywhere\internal\client\errors.go`

- [ ] **Step 1: Create `internal/client/errors.go`**

```go
// internal/client/errors.go
package client

import "fmt"

// ErrorCode mirrors the CLI's exit codes for failures originating in the
// client. cmd/everywhere maps these directly to os.Exit values.
type ErrorCode int

const (
    CodeOK         ErrorCode = 0
    CodeGeneric    ErrorCode = 1
    CodeUsage      ErrorCode = 2
    CodeConfig     ErrorCode = 3
    CodeUnreach    ErrorCode = 4 // server not running / wrong port / DNS / timeout
    CodeAuth       ErrorCode = 5 // 401 from server
    CodeUnexpected ErrorCode = 6 // got a response, but not Everything's shape
)

// ClientError wraps an underlying error with an ErrorCode that the CLI
// translates to its exit code.
type ClientError struct {
    Code ErrorCode
    Msg  string
    Err  error
}

func (e *ClientError) Error() string {
    if e.Err != nil {
        return fmt.Sprintf("%s: %v", e.Msg, e.Err)
    }
    return e.Msg
}

func (e *ClientError) Unwrap() error { return e.Err }

func unreach(host string, port int, cause error) *ClientError {
    return &ClientError{
        Code: CodeUnreach,
        Msg:  fmt.Sprintf("could not reach Everything at %s:%d", host, port),
        Err:  cause,
    }
}

func authFail(host string, port int) *ClientError {
    return &ClientError{
        Code: CodeAuth,
        Msg:  fmt.Sprintf("Everything at %s:%d rejected credentials (HTTP 401)", host, port),
    }
}

func unexpected(host string, port int, detail string) *ClientError {
    return &ClientError{
        Code: CodeUnexpected,
        Msg:  fmt.Sprintf("got a response from %s:%d but it doesn't look like Everything: %s", host, port, detail),
    }
}
```

- [ ] **Step 2: Verify it builds**

```
go build ./internal/client/...
```

- [ ] **Step 3: Commit**

```
git add internal/client/errors.go
git commit -m "feat(client): add ClientError with exit-code mapping"
```

---

### Task 2.3: Query type and URL builder, with tests

**Files:**
- Create: `D:\repo\everywhere\internal\client\query.go`
- Create: `D:\repo\everywhere\internal\client\query_test.go`

- [ ] **Step 1: Write failing tests**

```go
// internal/client/query_test.go
package client

import (
    "net/url"
    "strings"
    "testing"
)

func TestQuery_BuildSearch_Defaults(t *testing.T) {
    q := Query{Text: "*.pdf", Limit: 100}
    v := q.buildSearch()
    if v.Get("s") != "*.pdf" {
        t.Errorf("s: got %q", v.Get("s"))
    }
    if v.Get("j") != "1" {
        t.Errorf("j: got %q", v.Get("j"))
    }
    if v.Get("path_column") != "1" {
        t.Errorf("path_column should always be set")
    }
    if v.Get("count") != "100" {
        t.Errorf("count: got %q", v.Get("count"))
    }
    if v.Get("regex") != "" {
        t.Errorf("regex should not be set: got %q", v.Get("regex"))
    }
}

func TestQuery_BuildSearch_AllFlags(t *testing.T) {
    q := Query{
        Text:    `\d+\.log`,
        Limit:   50,
        Regex:   true,
        Case:    true,
        Sort:    "size",
        Columns: []string{"path", "size", "modified", "created"},
    }
    v := q.buildSearch()
    checks := map[string]string{
        "s":                    `\d+\.log`,
        "j":                    "1",
        "regex":                "1",
        "case":                 "1",
        "count":                "50",
        "sort":                 "size",
        "ascending":            "1",
        "path_column":          "1",
        "size_column":          "1",
        "date_modified_column": "1",
        "date_created_column":  "1",
    }
    for k, want := range checks {
        if got := v.Get(k); got != want {
            t.Errorf("%s: got %q, want %q", k, got, want)
        }
    }
}

func TestQuery_BuildCount(t *testing.T) {
    q := Query{Text: "*.pdf"}
    v := q.buildCount()
    if v.Get("s") != "*.pdf" || v.Get("j") != "1" {
        t.Errorf("got %v", v)
    }
    if v.Get("count") != "0" {
        t.Errorf("count: got %q, want 0", v.Get("count"))
    }
}

func TestQuery_FromPrefix(t *testing.T) {
    // --from D:\repo prepends path:"D:\repo " to the user's text.
    q := Query{Text: "*.pdf", From: `D:\repo`}
    v := q.buildSearch()
    s := v.Get("s")
    if !strings.HasPrefix(s, `path:"D:\repo" `) {
        t.Errorf("s: got %q, want path: prefix", s)
    }
    if !strings.HasSuffix(s, "*.pdf") {
        t.Errorf("s: got %q, want *.pdf suffix", s)
    }
}

func TestQuery_RejectInvalidSort(t *testing.T) {
    q := Query{Sort: "bogus"}
    if _, err := q.validate(); err == nil {
        t.Fatal("expected error for invalid sort")
    }
}

func TestQuery_RejectInvalidColumn(t *testing.T) {
    q := Query{Columns: []string{"path", "wat"}}
    if _, err := q.validate(); err == nil {
        t.Fatal("expected error for invalid column")
    }
}

// Make sure the URL encodes special chars cleanly.
func TestQuery_URLEncoding(t *testing.T) {
    q := Query{Text: `name with space & ampersand`}
    v := q.buildSearch()
    enc := v.Encode()
    parsed, err := url.ParseQuery(enc)
    if err != nil {
        t.Fatalf("ParseQuery: %v", err)
    }
    if parsed.Get("s") != `name with space & ampersand` {
        t.Errorf("round-trip: got %q", parsed.Get("s"))
    }
}
```

- [ ] **Step 2: Run tests, verify they fail with "Query undefined"**

```
go test ./internal/client/...
```

Expected: compile errors — `Query` not defined yet.

- [ ] **Step 3: Implement `internal/client/query.go`**

```go
// internal/client/query.go
package client

import (
    "fmt"
    "net/url"
    "strconv"
)

// Sort identifiers accepted by --sort, mapped to the strings Everything's
// HTTP API expects.
var sortMap = map[string]string{
    "name":     "name",
    "path":     "path",
    "size":     "size",
    "modified": "date_modified",
    "created":  "date_created",
}

// Column identifiers accepted by --columns, mapped to the
// `<x>_column=1` flags Everything's HTTP API expects. "path" is always
// requested implicitly and need not appear here, but is included so the
// validator accepts it as a user-facing label.
var columnMap = map[string]string{
    "path":     "path_column",
    "size":     "size_column",
    "modified": "date_modified_column",
    "created":  "date_created_column",
}

// Query is a typed search request. Construct directly from CLI flags.
type Query struct {
    Text    string   // user's search expression; passed verbatim as `s=`
    From    string   // optional path prefix; prepended as `path:"<from>" ` to Text
    Limit   int      // 0 means "no limit specified" — caller must supply default
    Regex   bool
    Case    bool
    Sort    string   // user-facing label: name|path|size|modified|created
    Columns []string // user-facing labels; "path" is always implicit
}

// validate returns the Query (with normalized fields) or an error suitable
// for surfacing as exit code 2 (usage).
func (q Query) validate() (Query, error) {
    if q.Sort != "" {
        if _, ok := sortMap[q.Sort]; !ok {
            return q, fmt.Errorf("invalid --sort %q (want: name, path, size, modified, created)", q.Sort)
        }
    }
    for _, c := range q.Columns {
        if _, ok := columnMap[c]; !ok {
            return q, fmt.Errorf("invalid --columns entry %q (want: path, size, modified, created)", c)
        }
    }
    return q, nil
}

// composedText returns the final `s=` value, applying --from if set.
// Everything's path operator is `path:"<dir>"` followed by other terms.
func (q Query) composedText() string {
    if q.From == "" {
        return q.Text
    }
    return fmt.Sprintf(`path:"%s" %s`, q.From, q.Text)
}

// buildSearch returns url.Values for a full-results search request.
func (q Query) buildSearch() url.Values {
    v := url.Values{}
    v.Set("s", q.composedText())
    v.Set("j", "1")
    v.Set("path_column", "1") // always; Result.Path requires it

    if q.Limit > 0 {
        v.Set("count", strconv.Itoa(q.Limit))
    }
    if q.Regex {
        v.Set("regex", "1")
    }
    if q.Case {
        v.Set("case", "1")
    }
    if q.Sort != "" {
        v.Set("sort", sortMap[q.Sort])
        v.Set("ascending", "1")
    }
    for _, c := range q.Columns {
        if k := columnMap[c]; k != "" && k != "path_column" {
            v.Set(k, "1")
        }
    }
    return v
}

// buildCount returns url.Values for a count-only request (count=0 makes
// Everything return totalResults without serializing rows).
func (q Query) buildCount() url.Values {
    v := url.Values{}
    v.Set("s", q.composedText())
    v.Set("j", "1")
    v.Set("count", "0")
    if q.Regex {
        v.Set("regex", "1")
    }
    if q.Case {
        v.Set("case", "1")
    }
    return v
}
```

- [ ] **Step 4: Run tests, verify pass**

```
go test ./internal/client/...
```

Expected: all pass.

- [ ] **Step 5: Commit**

```
git add internal/client/query.go internal/client/query_test.go
git commit -m "feat(client): add Query type and URL builder for Everything's HTTP API"
```

---

### Task 2.4: Client struct and HTTP plumbing

**Files:**
- Create: `D:\repo\everywhere\internal\client\client.go`

- [ ] **Step 1: Create `internal/client/client.go`**

```go
// internal/client/client.go
package client

import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "net"
    "net/http"
    "net/url"
    "strconv"
    "strings"
    "time"
)

// Client talks to one Everything HTTP server. Construct with New.
type Client struct {
    Host     string
    Port     int
    Username string
    Password string

    HTTP    *http.Client
    Timeout time.Duration
}

// Config is the subset of internal/config.Config that Client needs. Avoids
// an internal/config import cycle and keeps the package self-contained.
type Config struct {
    Host     string
    Port     int
    Username string
    Password string
    Timeout  time.Duration
}

// New constructs a Client from a config snapshot. Timeout is applied to
// the underlying http.Client.
func New(cfg Config) *Client {
    return &Client{
        Host:     cfg.Host,
        Port:     cfg.Port,
        Username: cfg.Username,
        Password: cfg.Password,
        Timeout:  cfg.Timeout,
        HTTP:     &http.Client{Timeout: cfg.Timeout},
    }
}

func (c *Client) base() string {
    return fmt.Sprintf("http://%s:%d/", c.Host, c.Port)
}

// Search returns up to Query.Limit matches.
func (c *Client) Search(ctx context.Context, q Query) ([]Result, error) {
    nq, err := q.validate()
    if err != nil {
        return nil, &ClientError{Code: CodeUsage, Msg: err.Error()}
    }
    raw, err := c.fetch(ctx, nq.buildSearch())
    if err != nil {
        return nil, err
    }
    return rawToResults(raw)
}

// Count returns the total number of matches, ignoring Limit.
func (c *Client) Count(ctx context.Context, q Query) (int, error) {
    nq, err := q.validate()
    if err != nil {
        return 0, &ClientError{Code: CodeUsage, Msg: err.Error()}
    }
    raw, err := c.fetch(ctx, nq.buildCount())
    if err != nil {
        return 0, err
    }
    return raw.TotalResults, nil
}

// Probe issues a minimal request to verify the server is reachable and is
// in fact Everything. Returns ServerInfo on success.
func (c *Client) Probe(ctx context.Context) (ServerInfo, error) {
    v := url.Values{}
    v.Set("s", "")
    v.Set("j", "1")
    v.Set("count", "0")

    req, err := c.newRequest(ctx, v)
    if err != nil {
        return ServerInfo{}, &ClientError{Code: CodeGeneric, Msg: "build probe request", Err: err}
    }
    resp, err := c.HTTP.Do(req)
    if err != nil {
        return ServerInfo{}, classifyTransport(c.Host, c.Port, err)
    }
    defer resp.Body.Close()

    info := ServerInfo{Host: c.Host, Port: c.Port}
    if s := resp.Header.Get("Server"); s != "" {
        info.Version = parseServerHeader(s)
    }
    if resp.StatusCode == http.StatusUnauthorized {
        return info, authFail(c.Host, c.Port)
    }
    if resp.StatusCode != http.StatusOK {
        return info, unexpected(c.Host, c.Port, fmt.Sprintf("HTTP %d", resp.StatusCode))
    }
    body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
    if err != nil {
        return info, &ClientError{Code: CodeGeneric, Msg: "read probe body", Err: err}
    }
    var raw rawResponse
    if jerr := json.Unmarshal(body, &raw); jerr != nil {
        return info, unexpected(c.Host, c.Port, "response was not Everything JSON")
    }
    return info, nil
}

func (c *Client) fetch(ctx context.Context, v url.Values) (rawResponse, error) {
    req, err := c.newRequest(ctx, v)
    if err != nil {
        return rawResponse{}, &ClientError{Code: CodeGeneric, Msg: "build request", Err: err}
    }
    resp, err := c.HTTP.Do(req)
    if err != nil {
        return rawResponse{}, classifyTransport(c.Host, c.Port, err)
    }
    defer resp.Body.Close()

    if resp.StatusCode == http.StatusUnauthorized {
        return rawResponse{}, authFail(c.Host, c.Port)
    }
    if resp.StatusCode != http.StatusOK {
        return rawResponse{}, unexpected(c.Host, c.Port, fmt.Sprintf("HTTP %d", resp.StatusCode))
    }
    // Cap response to a sane size to avoid pathological memory use; Everything
    // honours `count` so this is a defence in depth.
    body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20)) // 64 MiB
    if err != nil {
        return rawResponse{}, &ClientError{Code: CodeGeneric, Msg: "read response", Err: err}
    }
    var raw rawResponse
    if jerr := json.Unmarshal(body, &raw); jerr != nil {
        return rawResponse{}, unexpected(c.Host, c.Port, "response was not valid JSON")
    }
    return raw, nil
}

func (c *Client) newRequest(ctx context.Context, v url.Values) (*http.Request, error) {
    u := c.base() + "?" + v.Encode()
    req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
    if err != nil {
        return nil, err
    }
    req.Header.Set("Accept", "application/json")
    if c.Username != "" {
        req.SetBasicAuth(c.Username, c.Password)
    }
    return req, nil
}

// classifyTransport maps net/http transport errors to ClientError values.
// Connect-refused, DNS, and timeouts all become CodeUnreach.
func classifyTransport(host string, port int, err error) error {
    var nerr net.Error
    if errors.As(err, &nerr) && nerr.Timeout() {
        return unreach(host, port, err)
    }
    return unreach(host, port, err)
}

// parseServerHeader extracts a version-ish suffix from a Server header
// like "ES-Everything/1.4.1.1024". Returns the substring after the first
// "/", or the whole header if no slash is present.
func parseServerHeader(s string) string {
    if i := strings.IndexByte(s, '/'); i >= 0 && i+1 < len(s) {
        return s[i+1:]
    }
    return s
}

// rawToResults converts an Everything JSON response into []Result.
// Path is composed as path + os-separator + name. Size and date fields
// are parsed when present; missing/empty fields leave Result zero-valued.
func rawToResults(raw rawResponse) ([]Result, error) {
    out := make([]Result, 0, len(raw.Results))
    for _, e := range raw.Results {
        full := e.Name
        if e.Path != "" {
            full = e.Path + string(pathSeparator) + e.Name
        }
        r := Result{
            Path:  full,
            IsDir: strings.EqualFold(e.Type, "folder"),
        }
        if e.Size != "" {
            if n, err := strconv.ParseInt(e.Size, 10, 64); err == nil {
                r.Size = n
            }
        }
        if e.DateModified != "" {
            r.Modified = filetimeStringToTime(e.DateModified)
        }
        if e.DateCreated != "" {
            r.Created = filetimeStringToTime(e.DateCreated)
        }
        out = append(out, r)
    }
    return out, nil
}

// pathSeparator is hard-coded to '\\' because Everything is a Windows
// product and returns Windows-style paths regardless of the client OS.
// A Linux-hosted client just propagates them as-is.
const pathSeparator = '\\'

// filetimeStringToTime parses a Windows FILETIME string (100-nanosecond
// intervals since 1601-01-01 UTC). Returns the zero time on parse error.
func filetimeStringToTime(s string) time.Time {
    n, err := strconv.ParseInt(s, 10, 64)
    if err != nil {
        return time.Time{}
    }
    // Windows FILETIME epoch is 1601-01-01 UTC; Unix epoch is 1970-01-01
    // UTC. Difference is 11644473600 seconds = 116444736000000000 hundreds-of-ns.
    const epochDiff = 116444736000000000
    return time.Unix(0, (n-epochDiff)*100).UTC()
}
```

- [ ] **Step 2: Verify it builds**

```
go build ./internal/client/...
```

- [ ] **Step 3: Commit**

```
git add internal/client/client.go
git commit -m "feat(client): add Client with Search, Count, Probe and FILETIME parsing"
```

---

### Task 2.5: Client tests against httptest.Server

**Files:**
- Create: `D:\repo\everywhere\internal\client\client_test.go`

- [ ] **Step 1: Write failing tests**

```go
// internal/client/client_test.go
package client

import (
    "context"
    "encoding/json"
    "errors"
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
        // 132514800000000000 is 2021-01-01 UTC in Windows FILETIME.
        _ = json.NewEncoder(w).Encode(map[string]any{
            "totalResults": 1,
            "results": []map[string]any{{
                "type":          "file",
                "name":          "a.bin",
                "path":          `D:\x`,
                "size":          "12345",
                "date_modified": "132514800000000000",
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
    // Point at a port that refuses; httptest.Server isn't started.
    cfg := Config{
        Host:    "127.0.0.1",
        Port:    1, // privileged + nothing listens
        Timeout: 200 * time.Millisecond,
    }
    c := New(cfg)
    _, err := c.Search(context.Background(), Query{Text: "*"})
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
    _, cfg := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
        time.Sleep(500 * time.Millisecond)
        _, _ = w.Write([]byte(`{}`))
    })
    cfg.Timeout = 50 * time.Millisecond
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
```

- [ ] **Step 2: Run tests**

```
go test ./internal/client/...
```

Expected: all pass.

If `TestSearch_ConnectRefused` flakes because port 1 is reachable in CI (unlikely but possible), switch to allocating a listener and immediately closing it to get a known-dead port:

```go
ln, err := net.Listen("tcp", "127.0.0.1:0")
if err != nil { t.Fatal(err) }
addr := ln.Addr().(*net.TCPAddr)
ln.Close()
cfg := Config{Host: "127.0.0.1", Port: addr.Port, Timeout: 200 * time.Millisecond}
```

- [ ] **Step 3: Commit**

```
git add internal/client/client_test.go
git commit -m "test(client): cover happy path, auth, connect-refused, timeout, garbage body"
```

---

## Phase 3 — Output package

### Task 3.1: Output formatters with tests

**Files:**
- Create: `D:\repo\everywhere\internal\output\output.go`
- Create: `D:\repo\everywhere\internal\output\output_test.go`

- [ ] **Step 1: Write failing tests**

```go
// internal/output/output_test.go
package output

import (
    "bytes"
    "encoding/json"
    "strings"
    "testing"
    "time"

    "github.com/godspede/everywhere/internal/client"
)

func sampleResults() []client.Result {
    t1 := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
    return []client.Result{
        {Path: `D:\a\foo.pdf`, Size: 100, Modified: t1},
        {Path: `D:\b\bar.pdf`, Size: 200, Modified: t1.Add(24 * time.Hour)},
    }
}

func TestPaths_BarePathsOnePerLine(t *testing.T) {
    var buf bytes.Buffer
    if err := Paths(&buf, sampleResults(), 0); err != nil {
        t.Fatal(err)
    }
    want := "D:\\a\\foo.pdf\nD:\\b\\bar.pdf\n"
    if buf.String() != want {
        t.Errorf("got %q, want %q", buf.String(), want)
    }
}

func TestPaths_TruncationFooterToStderr(t *testing.T) {
    var stdout, stderr bytes.Buffer
    if err := PathsTo(&stdout, &stderr, sampleResults(), 423); err != nil {
        t.Fatal(err)
    }
    if !strings.Contains(stdout.String(), "D:\\a\\foo.pdf") {
        t.Errorf("stdout missing data: %q", stdout.String())
    }
    if !strings.Contains(stderr.String(), "423 more matches") {
        t.Errorf("stderr missing footer: %q", stderr.String())
    }
}

func TestColumns_TabSeparated(t *testing.T) {
    var buf bytes.Buffer
    if err := Columns(&buf, sampleResults(), []string{"path", "size", "modified"}); err != nil {
        t.Fatal(err)
    }
    lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
    if len(lines) != 2 {
        t.Fatalf("expected 2 lines, got %d", len(lines))
    }
    parts := strings.Split(lines[0], "\t")
    if len(parts) != 3 {
        t.Fatalf("cols: got %d, want 3", len(parts))
    }
    if parts[0] != `D:\a\foo.pdf` {
        t.Errorf("path col: got %q", parts[0])
    }
    if parts[1] != "100" {
        t.Errorf("size col: got %q", parts[1])
    }
    // modified is RFC3339
    if _, err := time.Parse(time.RFC3339, parts[2]); err != nil {
        t.Errorf("modified col not RFC3339: %q", parts[2])
    }
}

func TestJSON_AlwaysArray(t *testing.T) {
    cases := [][]client.Result{
        nil,
        {},
        sampleResults()[:1],
        sampleResults(),
    }
    for i, in := range cases {
        var buf bytes.Buffer
        if err := JSON(&buf, in); err != nil {
            t.Fatal(err)
        }
        var arr []map[string]any
        if err := json.Unmarshal(buf.Bytes(), &arr); err != nil {
            t.Fatalf("case %d: not an array: %v\n%s", i, err, buf.String())
        }
    }
}

func TestJSON_OmitsZeroFields(t *testing.T) {
    in := []client.Result{{Path: `D:\a`}} // no size, no times
    var buf bytes.Buffer
    if err := JSON(&buf, in); err != nil {
        t.Fatal(err)
    }
    s := buf.String()
    if strings.Contains(s, "size") || strings.Contains(s, "modified") || strings.Contains(s, "created") {
        t.Errorf("zero fields leaked into JSON: %s", s)
    }
}
```

- [ ] **Step 2: Run tests, verify they fail (compile errors)**

```
go test ./internal/output/...
```

Expected: undefined symbols.

- [ ] **Step 3: Implement `internal/output/output.go`**

```go
// internal/output/output.go
package output

import (
    "encoding/json"
    "fmt"
    "io"
    "strconv"
    "strings"
    "time"

    "github.com/godspede/everywhere/internal/client"
)

// Paths writes one absolute path per line to w. If truncatedBy > 0, a
// footer line is appended to the same writer ("… N more matches …").
// For the CLI default behaviour where the footer must go to stderr, use
// PathsTo instead.
func Paths(w io.Writer, results []client.Result, truncatedBy int) error {
    return PathsTo(w, w, results, truncatedBy)
}

// PathsTo writes paths to stdout and (if truncatedBy > 0) the truncation
// footer to stderr. Splitting them lets callers piping stdout to xargs
// avoid the footer.
func PathsTo(stdout, stderr io.Writer, results []client.Result, truncatedBy int) error {
    for _, r := range results {
        if _, err := fmt.Fprintln(stdout, r.Path); err != nil {
            return err
        }
    }
    if truncatedBy > 0 {
        _, err := fmt.Fprintf(stderr, "… %d more matches (use --limit, --count, or --json)\n", truncatedBy)
        return err
    }
    return nil
}

// Columns writes tab-separated rows. cols is the user-facing label set
// from the --columns flag; "path" is always present.
func Columns(w io.Writer, results []client.Result, cols []string) error {
    if len(cols) == 0 {
        cols = []string{"path"}
    }
    for _, r := range results {
        var parts []string
        for _, c := range cols {
            parts = append(parts, columnValue(r, c))
        }
        if _, err := fmt.Fprintln(w, strings.Join(parts, "\t")); err != nil {
            return err
        }
    }
    return nil
}

func columnValue(r client.Result, col string) string {
    switch col {
    case "path":
        return r.Path
    case "size":
        return strconv.FormatInt(r.Size, 10)
    case "modified":
        if r.Modified.IsZero() {
            return ""
        }
        return r.Modified.Format(time.RFC3339)
    case "created":
        if r.Created.IsZero() {
            return ""
        }
        return r.Created.Format(time.RFC3339)
    default:
        return ""
    }
}

// JSON writes a JSON array of result objects to w. Always emits an array,
// even for nil/empty input.
func JSON(w io.Writer, results []client.Result) error {
    if results == nil {
        results = []client.Result{}
    }
    enc := json.NewEncoder(w)
    return enc.Encode(results)
}
```

- [ ] **Step 4: Run tests**

```
go test ./internal/output/...
```

Expected: all pass.

- [ ] **Step 5: Commit**

```
git add internal/output/
git commit -m "feat(output): add Paths, Columns, JSON formatters with tests"
```

---

## Phase 4 — CLI wiring

### Task 4.1: main.go — flag parsing, subcommand dispatch, exit codes

**Files:**
- Create: `D:\repo\everywhere\cmd\everywhere\main.go`

This task does not have a separate test step — it's pure wiring. Behavior is covered end-to-end in Task 4.2.

- [ ] **Step 1: Create `cmd/everywhere/main.go`**

```go
// cmd/everywhere/main.go — CLI entry point. Wiring only: parses flags,
// loads config, dispatches to the right subcommand, maps errors to exit
// codes. All business logic lives in internal/.
package main

import (
    "context"
    "errors"
    "flag"
    "fmt"
    "io"
    "os"
    "strings"

    "github.com/godspede/everywhere/internal/client"
    "github.com/godspede/everywhere/internal/config"
    "github.com/godspede/everywhere/internal/output"
    "github.com/godspede/everywhere/internal/version"
)

func main() {
    code := run(os.Args[1:], os.Stdout, os.Stderr)
    os.Exit(code)
}

// run is main, but takes argv/streams so it can be smoke-tested from
// cmd/everywhere/main_test.go without spawning processes for every test.
func run(args []string, stdout, stderr io.Writer) int {
    fs := flag.NewFlagSet("everywhere", flag.ContinueOnError)
    fs.SetOutput(stderr)

    var (
        cfgPath = fs.String("config", config.DefaultConfigPath(), "path to config.toml")
        asJSON  = fs.Bool("json", false, "emit JSON instead of human-readable output")
        verbose = fs.Bool("verbose", false, "extra diagnostics on stderr")
        showVer = fs.Bool("version", false, "print version and exit")
    )
    fs.Usage = func() {
        fmt.Fprintln(stderr, usageText)
    }
    if err := fs.Parse(args); err != nil {
        if errors.Is(err, flag.ErrHelp) {
            return 0
        }
        return 2
    }

    if *showVer {
        fmt.Fprintln(stdout, version.String())
        return 0
    }

    rest := fs.Args()
    if len(rest) == 0 {
        fs.Usage()
        return 2
    }

    sub, subArgs := rest[0], rest[1:]
    switch sub {
    case "search":
        return runSearch(*cfgPath, *asJSON, *verbose, subArgs, stdout, stderr)
    case "count":
        return runCount(*cfgPath, *asJSON, subArgs, stdout, stderr)
    case "status":
        return runStatus(*cfgPath, *asJSON, stdout, stderr)
    case "config":
        return runConfig(*cfgPath, subArgs, stdout, stderr)
    case "help", "-h", "--help":
        fs.Usage()
        return 0
    default:
        fmt.Fprintf(stderr, "unknown subcommand: %s\n", sub)
        fs.Usage()
        return 2
    }
}

const usageText = `usage: everywhere [global flags] <subcommand> [args]

Subcommands:
  search <query>  -- find files; one path per line
  count <query>   -- print only the number of matches
  status          -- ping the HTTP server
  config path     -- print the active config file path

Global flags:
  --config <path>  override config file location
  --json           emit JSON
  --verbose        extra diagnostics
  --version        print version

Run 'everywhere search --help' for search-specific flags.`

// loadConfig is a small helper that maps config.Load failures to exit codes.
func loadConfig(path string, stderr io.Writer) (config.Config, int) {
    cfg, err := config.Load(path)
    if err != nil {
        fmt.Fprintln(stderr, err)
        return cfg, 3
    }
    return cfg, 0
}

func clientFromConfig(cfg config.Config) *client.Client {
    return client.New(client.Config{
        Host:     cfg.Host,
        Port:     cfg.Port,
        Username: cfg.Username,
        Password: cfg.Password,
        Timeout:  cfg.Timeout,
    })
}

func mapErr(err error, stderr io.Writer) int {
    if err == nil {
        return 0
    }
    var ce *client.ClientError
    if errors.As(err, &ce) {
        switch ce.Code {
        case client.CodeUnreach:
            fmt.Fprintln(stderr, ce.Error())
            fmt.Fprintln(stderr, unreachHint)
        case client.CodeAuth:
            fmt.Fprintln(stderr, ce.Error())
            fmt.Fprintln(stderr, "Check `username` and `password` in your config and Everything's HTTP Server settings.")
        case client.CodeUnexpected:
            fmt.Fprintln(stderr, ce.Error())
        default:
            fmt.Fprintln(stderr, ce.Error())
        }
        return int(ce.Code)
    }
    fmt.Fprintln(stderr, err)
    return 1
}

const unreachHint = `If Everything is not running: install or start it from https://www.voidtools.com/
If it is running but the HTTP server is off: open Everything → Tools → Options → HTTP Server, check 'Enable HTTP server', set the port to match your config, click OK, restart Everything.
If the port is wrong: edit your config to match Everything's HTTP Server port.`

// ----- search -----

func runSearch(cfgPath string, asJSON, verbose bool, args []string, stdout, stderr io.Writer) int {
    fs := flag.NewFlagSet("search", flag.ContinueOnError)
    fs.SetOutput(stderr)
    var (
        limit   = fs.Int("limit", 0, "max results (overrides config default_limit)")
        regex   = fs.Bool("regex", false, "treat query as regex")
        caseSn  = fs.Bool("case", false, "case-sensitive match")
        sortBy  = fs.String("sort", "name", "sort by: name|path|size|modified|created")
        cols    = fs.String("columns", "", "comma-separated columns: path,size,modified,created")
        from    = fs.String("from", "", "restrict to a path prefix (Everything's path: operator)")
    )
    if err := fs.Parse(args); err != nil {
        return 2
    }
    rest := fs.Args()
    if len(rest) == 0 {
        fmt.Fprintln(stderr, "usage: everywhere search <query> [flags]")
        return 2
    }
    queryText := strings.Join(rest, " ")

    cfg, code := loadConfig(cfgPath, stderr)
    if code != 0 {
        return code
    }

    if *limit == 0 {
        *limit = cfg.DefaultLimit
    }
    var columns []string
    if *cols != "" {
        for _, c := range strings.Split(*cols, ",") {
            columns = append(columns, strings.TrimSpace(c))
        }
    }

    q := client.Query{
        Text:    queryText,
        From:    *from,
        Limit:   *limit + 1, // ask for one extra so we can detect truncation
        Regex:   *regex,
        Case:    *caseSn,
        Sort:    *sortBy,
        Columns: columns,
    }

    c := clientFromConfig(cfg)
    res, err := c.Search(context.Background(), q)
    if err != nil {
        return mapErr(err, stderr)
    }

    truncatedBy := 0
    if len(res) > *limit {
        truncatedBy = -1 // signal "more matches but exact count unknown"
        res = res[:*limit]
    }
    if truncatedBy != 0 || verbose {
        // Get the real total to make the truncation message helpful.
        if n, cerr := c.Count(context.Background(), client.Query{Text: queryText, From: *from, Regex: *regex, Case: *caseSn}); cerr == nil {
            truncatedBy = n - *limit
            if truncatedBy < 0 {
                truncatedBy = 0
            }
        } else {
            truncatedBy = 0 // best-effort; don't fail search because count failed
        }
    }

    switch {
    case asJSON:
        return mapErr(output.JSON(stdout, res), stderr)
    case len(columns) > 1 || (len(columns) == 1 && columns[0] != "path"):
        if err := output.Columns(stdout, res, columns); err != nil {
            return mapErr(err, stderr)
        }
        if truncatedBy > 0 {
            fmt.Fprintf(stderr, "… %d more matches (use --limit, --count, or --json)\n", truncatedBy)
        }
        return 0
    default:
        return mapErr(output.PathsTo(stdout, stderr, res, truncatedBy), stderr)
    }
}

// ----- count -----

func runCount(cfgPath string, asJSON bool, args []string, stdout, stderr io.Writer) int {
    fs := flag.NewFlagSet("count", flag.ContinueOnError)
    fs.SetOutput(stderr)
    regex := fs.Bool("regex", false, "treat query as regex")
    caseSn := fs.Bool("case", false, "case-sensitive match")
    from := fs.String("from", "", "restrict to a path prefix")
    if err := fs.Parse(args); err != nil {
        return 2
    }
    rest := fs.Args()
    if len(rest) == 0 {
        fmt.Fprintln(stderr, "usage: everywhere count <query> [flags]")
        return 2
    }
    queryText := strings.Join(rest, " ")

    cfg, code := loadConfig(cfgPath, stderr)
    if code != 0 {
        return code
    }
    c := clientFromConfig(cfg)
    n, err := c.Count(context.Background(), client.Query{Text: queryText, From: *from, Regex: *regex, Case: *caseSn})
    if err != nil {
        return mapErr(err, stderr)
    }
    if asJSON {
        fmt.Fprintf(stdout, "{\"count\": %d}\n", n)
    } else {
        fmt.Fprintln(stdout, n)
    }
    return 0
}

// ----- status -----

func runStatus(cfgPath string, asJSON bool, stdout, stderr io.Writer) int {
    cfg, code := loadConfig(cfgPath, stderr)
    if code != 0 {
        return code
    }
    c := clientFromConfig(cfg)
    info, err := c.Probe(context.Background())
    if err != nil {
        if asJSON {
            fmt.Fprintf(stdout, "{\"ok\": false}\n")
        }
        return mapErr(err, stderr)
    }
    if asJSON {
        fmt.Fprintf(stdout, "{\"ok\": true, \"host\": %q, \"port\": %d, \"version\": %q}\n", info.Host, info.Port, info.Version)
    } else {
        if info.Version != "" {
            fmt.Fprintf(stdout, "ok — Everything %s at %s:%d\n", info.Version, info.Host, info.Port)
        } else {
            fmt.Fprintf(stdout, "ok — server at %s:%d\n", info.Host, info.Port)
        }
    }
    return 0
}

// ----- config -----

func runConfig(cfgPath string, args []string, stdout, stderr io.Writer) int {
    if len(args) != 1 || args[0] != "path" {
        fmt.Fprintln(stderr, "usage: everywhere config path")
        return 2
    }
    fmt.Fprintln(stdout, cfgPath)
    return 0
}
```

- [ ] **Step 2: Verify it builds**

```
go build ./cmd/everywhere/...
```

Expected: produces no output. A binary `everywhere.exe` (Windows) or `everywhere` may appear in the working directory; that's fine.

- [ ] **Step 3: Smoke-run with --help**

```
go run ./cmd/everywhere --help
```

Expected: usage text on stderr, exit 0.

- [ ] **Step 4: Commit**

```
git add cmd/everywhere/main.go
git commit -m "feat(cmd): add CLI with search, count, status, config subcommands"
```

---

### Task 4.2: End-to-end smoke tests for the CLI

**Files:**
- Create: `D:\repo\everywhere\cmd\everywhere\main_test.go`

- [ ] **Step 1: Write failing tests**

```go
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

// fakeEverythingServer returns an httptest server and a config file path
// pointing at it. The server responds with the given handler.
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
    // Write a config pointing at a dead port.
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
    _, _, code := runWithArgs("--config", cfg, "search", "*.pdf", "--sort", "bogus")
    if code != 2 {
        t.Errorf("exit: got %d, want 2", code)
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
```

- [ ] **Step 2: Run tests**

```
go test ./cmd/everywhere/...
```

Expected: all pass.

The `--sort bogus` test depends on `Query.validate()` returning a usage error before the request fires. Since `runSearch` does call `c.Search(...)` (which calls `validate`), the `CodeUsage` (2) propagates through `mapErr`. Verify by reading the failure message.

- [ ] **Step 3: Run the full test suite to make sure nothing else broke**

```
go test ./...
```

Expected: all pass on every package.

- [ ] **Step 4: Commit**

```
git add cmd/everywhere/main_test.go
git commit -m "test(cmd): end-to-end smoke tests for search, count, status, config, errors"
```

---

## Phase 5 — Skill file

### Task 5.1: Write `skills/everywhere/SKILL.md`

**Files:**
- Create: `D:\repo\everywhere\skills\everywhere\SKILL.md`

- [ ] **Step 1: Create the skill file**

The SKILL.md must:
- Have YAML frontmatter with `name: everywhere` and a `description:` that lists the firing triggers.
- NOT scope itself to bridge sessions (unlike ghosthost).
- Teach Claude: when to use, when NOT to use (project-relative searches → Glob/Grep, content searches → Grep), Everything's search syntax, the count-before-search habit, the exit-code-to-action mapping.

```markdown
---
name: everywhere
description: Use when Claude needs to find files anywhere on the user's machine outside the immediate project directory — by name, extension, path, size, or date. Faster and cheaper than `find` / `Get-ChildItem -Recurse` / `os.walk`. Use also when the user asks "where did I put X" or wants a count of files matching a pattern. SKIP for project-relative searches (use Glob/Grep) and for content searches (Everything indexes filenames, not contents — use Grep).
---

# everywhere skill

`everywhere` is a thin Go CLI in front of voidtools'
[Everything](https://www.voidtools.com/) HTTP server. Everything maintains
a real-time index of the user's filesystem; this CLI lets Claude query that
index in one HTTP call instead of writing a one-off `find` / `os.walk` /
`glob.glob` script.

## When to use

Reach for `everywhere` when:

1. **You need to locate files outside the immediate working directory.**
   "Find every `.ipynb` under `D:\`", "where is the user's most recent
   `.csv`", "any `package.json` on this machine that imports `react@18`?"
2. **You're about to write `find`, `Get-ChildItem -Recurse`, `os.walk`,
   `glob.glob`, `dir /s`, or any other filesystem-walking script.** Stop
   and use `everywhere` instead. It's faster, cheaper in tokens, and
   doesn't read directories Claude doesn't have permission to traverse.
3. **You need a count before committing to a strategy.** "How many `.log`
   files are there under `C:\Users\me\`?" → run `everywhere count` first;
   if the answer is 80 000, redesign your approach before listing them.

## When NOT to use

Do not invoke `everywhere` for:

- **Project-relative searches.** If the user is asking about files inside
  the current Claude Code working directory, use `Glob` / `Grep`. Those
  are cheaper, sandboxed, respect `.gitignore`, and don't require
  Everything to be running.
- **Content searches.** Everything indexes filenames and metadata only.
  "Find files containing the string `foo`" → use `Grep`. `everywhere`
  cannot help.
- **One-off path checks.** If you already have an absolute path and want
  to know whether the file exists, just `Read` it (or use the OS).

## How to use

The general shape:

    everywhere search <query> [flags]
    everywhere count <query> [flags]
    everywhere status

`search` writes one absolute path per line to stdout. `count` writes a
single integer. `status` confirms the HTTP server is reachable.

### Token-minimized defaults

Default `search` output is bare paths, capped at the configured
`default_limit` (100 by default). If results are truncated, a footer
goes to **stderr** so piping to `xargs` is clean:

    $ everywhere search "*.pdf" --from D:\repo
    D:\repo\foo\spec.pdf
    D:\repo\bar\notes.pdf
    …
    … 423 more matches (use --limit, --count, or --json)   # stderr

Pass `--json` only when you actually need structured fields. The schema
is always a JSON array (even for zero or one result), with `path` always
present and `size`/`modified`/`created` only when requested via
`--columns`.

### Useful Everything search syntax

Everything supports a rich query language. The ones that matter most for
Claude (pulled from the Everything documentation):

| Syntax | Matches |
|---|---|
| `*.pdf` | files ending in `.pdf` |
| `report-*.csv` | wildcard within a filename |
| `ext:pdf` | extension is exactly `pdf` |
| `path:foo` | substring match against the directory path |
| `path:"D:\repo\bar"` | quoted path operator (use this with `--from`) |
| `size:>1mb` | size operators: `>`, `<`, `>=`, `<=`, units `kb`/`mb`/`gb` |
| `dm:today` | date modified: `today`, `yesterday`, `thisweek`, `thismonth`, `2024`, `2024-01`, `2024-01-15`, `>2024-01-01` |
| `dc:2024` | date created (same syntax as `dm:`) |
| `!*.tmp` | negation: exclude `.tmp` files |
| `*.pdf | *.docx` | OR (note: pipe must be surrounded by spaces) |
| `folder:` | match folders only |
| `file:` | match files only |

The `--from <dir>` flag is sugar for `path:"<dir>"` prepended to the
query — use it when you know the search should be rooted somewhere
specific.

### Prefer `count` before `search` for big result sets

If the user's request might match thousands of files, run `count` first.
It's a single HTTP round trip and Everything returns the count without
serializing rows.

    $ everywhere count "*.log"
    142847

If the answer is large, ask the user to refine the query, or be explicit
that you'll cap the listing.

### Examples

Find all PDFs modified this week:

    everywhere search "*.pdf dm:thisweek"

Find every `package.json` outside `node_modules`:

    everywhere search "package.json !path:node_modules"

Count `.ipynb` files under the user's `D:\` drive:

    everywhere count "ext:ipynb" --from D:\

## Exit codes

| Code | Meaning | What Claude should do |
|---:|---|---|
| 0 | success (zero matches is still success) | proceed |
| 1 | generic error | report to user, do not retry blindly |
| 2 | usage error (bad flags, malformed regex) | inspect the message, fix the call |
| 3 | config missing or invalid | a template was just written; tell the user the path and ask them to edit it |
| 4 | HTTP server unreachable | surface the multi-line message **verbatim** — it walks the user through enabling Everything's HTTP server. Do **not** retry. |
| 5 | auth failed (HTTP 401) | tell the user to check `username`/`password` in the config; do not retry without their input |
| 6 | unexpected response | something else may be listening on the configured port; surface the message |

### Exit 4 onboarding flow (most common)

When `everywhere` exits 4, the stderr message tells the user how to enable
Everything's HTTP server. Forward it as-is. Do not write your own version.
Specifically: **do not retry the same command** — Everything is not
running, or the port is wrong, and another HTTP call won't change that.

## What ships in the JSON

`everywhere --json search ...` emits an array. Each element always has
`path`. Optional fields appear only when the corresponding `--columns`
entry was passed:

```json
[
  {
    "path": "D:\\repo\\foo\\spec.pdf",
    "size": 12345,
    "modified": "2026-04-20T14:32:08Z"
  }
]
```

Times are RFC3339 in UTC. `is_dir` is `true` for directory matches and
omitted for files.
```

- [ ] **Step 2: Verify the markdown renders cleanly**

Open the file in a markdown previewer (or just spot-check the table syntax). Everything should look right.

- [ ] **Step 3: Commit**

```
git add skills/everywhere/SKILL.md
git commit -m "feat(skill): add Claude Code skill for everywhere"
```

---

## Phase 6 — Documentation

### Task 6.1: README.md

**Files:**
- Create: `D:\repo\everywhere\README.md`

- [ ] **Step 1: Write README.md**

```markdown
# everywhere

A small Go CLI in front of [voidtools'
Everything](https://www.voidtools.com/) HTTP server. Built so Claude
Code (and humans) can search the local filesystem fast — without
spawning a `find` / `Get-ChildItem -Recurse` / Python `os.walk` for
every query.

Pairs with a [Claude Code skill](skills/everywhere/SKILL.md) that
teaches Claude when to use the tool, when not to, and the bits of
Everything's search syntax that actually pay off.

## Status

Pre-1.0. CLI surface is stable; flag and exit-code conventions follow
[ghosthost](https://github.com/godspede/ghosthost).

## Install

```sh
go install github.com/godspede/everywhere/cmd/everywhere@latest
```

Or download a prebuilt binary from the
[Releases](https://github.com/godspede/everywhere/releases) page.

## Quickstart

1. **Install Everything** from <https://www.voidtools.com/>.
2. **Enable the HTTP server**: open Everything → Tools → Options →
   HTTP Server → check "Enable HTTP server", set a port (the default
   is 80; pick something like 8420 if 80 is in use), click OK, and
   restart Everything.
3. **Run any everywhere command** — the first run writes a config
   template and tells you where it is:

   ```sh
   everywhere status
   ```

4. **Edit the config** to match the port (and `username`/`password`,
   if you set them in Everything):

   - Windows: `%APPDATA%\everywhere\config.toml`
   - Linux/macOS: `~/.config/everywhere/config.toml`

5. **Search**:

   ```sh
   everywhere search "*.pdf"
   everywhere search "*.pdf" --from D:\repo --limit 50
   everywhere count "ext:log dm:today"
   ```

## Subcommands

| Command | What it does |
|---|---|
| `everywhere search <query>` | one absolute path per line |
| `everywhere count <query>` | a single integer to stdout |
| `everywhere status` | pings the HTTP server; prints `ok` + version |
| `everywhere config path` | absolute path to the active config file |

Global flags: `--config <path>`, `--json`, `--verbose`, `--version`.

`search` flags: `--limit N`, `--regex`, `--case`, `--sort
name|path|size|modified|created`, `--columns path,size,modified,created`,
`--from <dir>`.

## Exit codes

| Code | Meaning |
|---:|---|
| 0 | success (zero matches is still success) |
| 1 | generic error |
| 2 | usage error |
| 3 | config missing or invalid (template written for you on first run) |
| 4 | HTTP server unreachable — the message tells you how to fix it |
| 5 | auth failed |
| 6 | unexpected response (probably wrong port) |

## Security note

Everything's HTTP server speaks **plain HTTP**, not HTTPS. The
`username`/`password` and the search results both travel in the clear.
That is fine on `127.0.0.1`, fine over Tailscale (encrypted transit),
and **not fine** on any open network. Do not expose Everything's HTTP
server to the public internet.

If you want to query a remote Windows machine, the recommended setup is
Tailscale: install Tailscale on both ends, set `host = "windows-pc.tail-XYZ.ts.net"`
in the config, and you're done. The Linux build of `everywhere` exists
specifically for this case (Linux laptop / WSL → Tailscale → Windows
host running Everything).

## Claude Code skill

Per-user install:

```sh
# macOS / Linux
mkdir -p ~/.claude/skills/everywhere
cp skills/everywhere/SKILL.md ~/.claude/skills/everywhere/SKILL.md
```

```powershell
# Windows
New-Item -ItemType Directory -Force "$env:USERPROFILE\.claude\skills\everywhere"
Copy-Item skills\everywhere\SKILL.md "$env:USERPROFILE\.claude\skills\everywhere\SKILL.md"
```

Restart Claude after copying.

## License

MIT, see [LICENSE](LICENSE).
```

- [ ] **Step 2: Commit**

```
git add README.md
git commit -m "docs: add README"
```

---

### Task 6.2: INSTALL.md

**Files:**
- Create: `D:\repo\everywhere\INSTALL.md`

- [ ] **Step 1: Write INSTALL.md**

```markdown
# Installing everywhere

## Option 1: Prebuilt binaries (recommended)

Download from the
[Releases](https://github.com/godspede/everywhere/releases) page. Each
release ships:

- `everywhere_<version>_windows_amd64.zip`
- `everywhere_<version>_linux_amd64.zip`
- `everywhere_<version>_linux_arm64.zip`

Each archive contains the binary, `LICENSE`, and `README.md`. Drop the
binary somewhere on your `PATH`.

## Option 2: `go install`

```sh
go install github.com/godspede/everywhere/cmd/everywhere@latest
```

This puts the binary in `$(go env GOBIN)` (defaults to
`$(go env GOPATH)/bin`). Add that directory to your `PATH` if you
haven't.

## Option 3: Build from source

```sh
git clone https://github.com/godspede/everywhere.git
cd everywhere
go build -o everywhere ./cmd/everywhere
```

## Default config paths

- Windows: `%APPDATA%\everywhere\config.toml`
- Linux/macOS: `~/.config/everywhere/config.toml`

Override on any command with `--config <path>`. The first run of any
command writes a template at the default location and exits with a
helpful message.

## Verifying the install

After installing Everything and enabling its HTTP server:

```sh
everywhere status
```

Expected output:

```
ok — Everything 1.4.1.1024 at 127.0.0.1:8420
```

If you see exit code 4, the stderr message walks you through enabling
the HTTP server in Everything's settings.

## Skill install

```sh
# macOS / Linux
mkdir -p ~/.claude/skills/everywhere
cp skills/everywhere/SKILL.md ~/.claude/skills/everywhere/SKILL.md
```

```powershell
# Windows (PowerShell)
New-Item -ItemType Directory -Force "$env:USERPROFILE\.claude\skills\everywhere"
Copy-Item skills\everywhere\SKILL.md "$env:USERPROFILE\.claude\skills\everywhere\SKILL.md"
```

Restart Claude after copying.
```

- [ ] **Step 2: Commit**

```
git add INSTALL.md
git commit -m "docs: add INSTALL.md"
```

---

### Task 6.3: CLAUDE.md (operator checklist)

**Files:**
- Create: `D:\repo\everywhere\CLAUDE.md`

- [ ] **Step 1: Write CLAUDE.md**

```markdown
# CLAUDE.md — everywhere operator checklist

End-to-end setup and smoke-test checklist for `everywhere`, written for
a coding LLM (or human operator) bringing the tool up on a fresh
machine.

## Prerequisites

- Go 1.25 or newer (`go version`).
- [Everything](https://www.voidtools.com/) installed and running on
  the host whose filesystem you want to search.
- A network path from the device running `everywhere` to the host
  running Everything. Localhost is fine; Tailscale is the recommended
  remote setup; any other VPN works the same way.

## 1. Install the binary

```sh
go install github.com/godspede/everywhere/cmd/everywhere@latest
```

Confirm:

```sh
everywhere --version
everywhere --help
```

## 2. Enable Everything's HTTP server

In Everything: Tools → Options → HTTP Server → tick "Enable HTTP
server". Set a port (default 80, but use something like 8420 if 80 is
in use by another service). Optionally set Username/Password. Click
OK. Restart Everything.

Confirm with a browser: visit `http://127.0.0.1:<port>` and you should
see Everything's HTTP search UI.

## 3. Initialize the config

Running any `everywhere` command with no config in place writes a
template and exits:

```sh
everywhere status
```

Default config paths:

- Windows: `%APPDATA%\everywhere\config.toml`
- Linux/macOS: `~/.config/everywhere/config.toml`

Edit the file. The fields that must match Everything's settings:

```toml
host     = "127.0.0.1"   # or the remote machine's tailnet/LAN address
port     = 8420          # match Everything's HTTP Server port
username = ""            # leave empty if not set in Everything
password = ""
default_limit = 100
timeout = "5s"
```

## 4. First search — sanity check

```sh
everywhere status
everywhere search "*.exe" --limit 5
everywhere count "ext:txt"
```

Expected:

- `status` prints `ok — Everything <version> at <host>:<port>`.
- `search` prints up to 5 absolute paths.
- `count` prints a single integer.

## 5. Install the Claude skill

Per-user, identical to the ghosthost pattern:

```sh
# macOS / Linux
mkdir -p ~/.claude/skills/everywhere
cp skills/everywhere/SKILL.md ~/.claude/skills/everywhere/SKILL.md
```

```powershell
# Windows
New-Item -ItemType Directory -Force "$env:USERPROFILE\.claude\skills\everywhere"
Copy-Item skills\everywhere\SKILL.md "$env:USERPROFILE\.claude\skills\everywhere\SKILL.md"
```

Restart Claude.

## Troubleshooting

- **Exit 3, "config missing".** A template was just written. Edit it
  and re-run.
- **Exit 4, "could not reach Everything at host:port".** Either
  Everything is not running, the HTTP server isn't enabled, or the
  port in `config.toml` doesn't match Everything's setting. The stderr
  message walks through all three cases.
- **Exit 5, "rejected credentials".** `username`/`password` in the
  config don't match Everything's HTTP Server settings.
- **Exit 6, "doesn't look like Everything".** Something else is
  listening on the configured port. Pick a different port in
  Everything and update the config.

## Validation checklist

- [ ] `go version` reports 1.25 or newer.
- [ ] `everywhere --help` runs.
- [ ] Everything is running with HTTP Server enabled.
- [ ] Browser can hit `http://<host>:<port>` and see Everything's UI.
- [ ] Config file exists; `host` and `port` are correct.
- [ ] `everywhere status` prints `ok — Everything <version> at <host>:<port>`.
- [ ] `everywhere search "*.exe" --limit 5` prints up to 5 paths.
- [ ] `everywhere count "ext:txt"` prints an integer.
- [ ] `skills/everywhere/SKILL.md` is installed at `~/.claude/skills/everywhere/SKILL.md` and Claude has been restarted.
```

- [ ] **Step 2: Commit**

```
git add CLAUDE.md
git commit -m "docs: add operator checklist (CLAUDE.md)"
```

---

### Task 6.4: CONTRIBUTING.md, SECURITY.md, CODE_OF_CONDUCT.md

**Files:**
- Create: `D:\repo\everywhere\CONTRIBUTING.md`
- Create: `D:\repo\everywhere\SECURITY.md`
- Create: `D:\repo\everywhere\CODE_OF_CONDUCT.md`

- [ ] **Step 1: CONTRIBUTING.md**

```markdown
# Contributing to everywhere

Thanks for thinking about contributing.

## Ground rules

- One change per PR. If you find tangentially-related issues while
  working, file them separately.
- Keep `cmd/everywhere/main.go` as wiring only — business logic lives
  in `internal/`.
- New behavior gets a test. Bug fixes get a regression test that
  fails before your fix and passes after.
- `go test ./...` and `go vet ./...` must pass on Windows and Linux.
- Run `gofmt -s -w` on your changes.

## Local dev loop

```sh
go test ./...
go run ./cmd/everywhere status
```

## Releases

Tags matching `v*.*.*` trigger a GoReleaser build that produces signed
Windows and Linux binaries. Maintainers cut releases.
```

- [ ] **Step 2: SECURITY.md**

```markdown
# Security policy

## Threat model

`everywhere` is a thin client for Everything's HTTP server. The
security boundary is whatever transport sits between the client and
the server.

- Everything's HTTP server is plain HTTP (no TLS). Credentials and
  responses travel in the clear.
- The HTTP Basic auth in Everything's settings is a weak credential by
  design — it's not protection against an attacker on the same
  network.
- `everywhere` does not introduce new privileges; it can only return
  information that Everything's HTTP server already exposes.

## Recommended deployment

- Bind Everything's HTTP server to `127.0.0.1` for local-only use, or
  to a Tailscale interface (`tailscale0` on Linux, the tailnet IP on
  Windows) for remote use.
- **Do not expose Everything's HTTP server to the public internet.**
- For untrusted networks, terminate TLS in front of Everything with a
  reverse proxy (Caddy, nginx, Cloudflare Tunnel) and update
  `everywhere`'s config to point at the proxy. (TLS support inside
  `everywhere` is a future feature; the current binary speaks plain
  HTTP only.)

## Reporting a vulnerability

Email the maintainer (see git log). For non-sensitive issues, open a
GitHub issue.
```

- [ ] **Step 3: CODE_OF_CONDUCT.md** — copy from `D:\repo\ghosthost\CODE_OF_CONDUCT.md` verbatim, replacing only the project name.

- [ ] **Step 4: Commit**

```
git add CONTRIBUTING.md SECURITY.md CODE_OF_CONDUCT.md
git commit -m "docs: add contributor / security / coc docs"
```

---

## Phase 7 — CI and releases

### Task 7.1: CI workflow

**Files:**
- Create: `D:\repo\everywhere\.github\workflows\ci.yml`

- [ ] **Step 1: Create the workflow**

```yaml
name: CI

on:
  push:
    branches: [main]
  pull_request:

jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: stable
          check-latest: true
          cache: true
      - run: go vet ./...
      - run: go test -race ./...
      - name: govulncheck
        run: go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

This is a pared-down version of ghosthost's `ci.yml` — no smoke test
target (we don't need one separate from the unit tests), no `gosec`
(this binary doesn't open user-supplied filesystem paths, so the
G304-style alerts that ghosthost has to suppress don't apply), no fuzz
target (URL-builder fuzzing has poor return on time invested for this
codebase). Add them later if a specific bug or audit calls for it.

- [ ] **Step 2: Commit**

```
git add .github/workflows/ci.yml
git commit -m "ci: add test/vet/govulncheck workflow on ubuntu and windows"
```

---

### Task 7.2: GoReleaser config and release workflow

**Files:**
- Create: `D:\repo\everywhere\.goreleaser.yaml`
- Create: `D:\repo\everywhere\.github\workflows\release.yml`

- [ ] **Step 1: Create `.goreleaser.yaml`**

```yaml
version: 2
project_name: everywhere

builds:
  - id: everywhere
    main: ./cmd/everywhere
    binary: everywhere
    env:
      - CGO_ENABLED=0
    targets:
      - windows_amd64
      - linux_amd64
      - linux_arm64
    ldflags:
      - -s -w
      - -X github.com/godspede/everywhere/internal/version.Version={{.Version}}
      - -X github.com/godspede/everywhere/internal/version.Commit={{.ShortCommit}}

archives:
  - formats: [ zip ]
    name_template: >-
      {{ .ProjectName }}_{{ .Version }}_{{ .Os }}_{{ .Arch }}

checksum:
  name_template: checksums.txt

release:
  github:
    owner: godspede
    name: everywhere

signs:
  - cmd: cosign
    args:
      - sign-blob
      - --yes
      - --output-signature=${signature}
      - ${artifact}
    artifacts: all
```

This intentionally drops the `darwin_amd64` and `darwin_arm64` targets
ghosthost ships — Everything has no macOS build, so a Mac binary would
only be useful for hitting a remote Windows host (which the Linux
binary already covers via WSL/SSH). Re-add later if asked.

- [ ] **Step 2: Create `.github/workflows/release.yml`**

```yaml
name: Release

on:
  push:
    tags:
      - 'v*'

permissions:
  contents: write
  id-token: write

jobs:
  goreleaser:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - uses: actions/setup-go@v5
        with:
          go-version: stable
          check-latest: true
          cache: true

      - name: Install cosign
        uses: sigstore/cosign-installer@v3

      - name: Run GoReleaser
        uses: goreleaser/goreleaser-action@v6
        with:
          version: latest
          args: release --clean
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}
```

- [ ] **Step 3: Validate the GoReleaser config locally** (optional but recommended)

If GoReleaser is installed:

```sh
goreleaser check
```

Expected: `config is valid`. If GoReleaser is not installed, skip — CI will catch issues.

- [ ] **Step 4: Commit**

```
git add .goreleaser.yaml .github/workflows/release.yml
git commit -m "ci: add goreleaser config and release workflow"
```

---

## Phase 8 — Final integration check

### Task 8.1: Full test suite + manual smoke run

- [ ] **Step 1: Run the full test suite**

```sh
go vet ./...
go test -race ./...
```

Expected: all pass.

- [ ] **Step 2: Build the binary**

```sh
go build -o everywhere.exe ./cmd/everywhere
```

Expected: `everywhere.exe` produced in working dir.

- [ ] **Step 3: Manual smoke test against the user's actual Everything install**

The user's local Everything is configured on port 8420 (per the
brainstorming session). Adjust the config file at
`%APPDATA%\everywhere\config.toml` accordingly, then:

```sh
.\everywhere.exe status
.\everywhere.exe search "*.toml" --limit 5
.\everywhere.exe count "*.toml"
```

Expected: each command exits 0; `status` reports `ok — Everything <version> at 127.0.0.1:8420`; `search` prints up to 5 absolute paths; `count` prints an integer.

If any of the above fail, **stop and diagnose** before declaring the implementation done. The exit codes from §6.3's troubleshooting section are designed to make the failure diagnosable.

- [ ] **Step 4: Verify CI would pass** (optional, requires `act` or a draft PR)

If you have access to `act` or can push to a draft PR, do that to verify both `ubuntu-latest` and `windows-latest` matrix jobs pass.

- [ ] **Step 5: Commit any cleanups**

If the smoke test surfaced bugs, fix them with normal failing-test-first discipline and commit. If everything passed, no commit needed at this step — declare the implementation complete.

---

## Self-review notes

This plan was self-reviewed against the spec at
[docs/superpowers/specs/2026-04-25-everywhere-design.md](../specs/2026-04-25-everywhere-design.md):

- **Spec coverage:** every section of the spec maps to at least one
  task. Architecture → Phases 1-4. Configuration → Phase 1.
  Commands/output → Phase 4. Skill → Phase 5. Testing strategy →
  embedded in every phase. Releases → Phase 7. Repo polish →
  Phase 6.
- **Spec open questions resolved during plan authoring:**
  - Sort field names: spec listed `name|path|size|modified|created`;
    plan maps these to Everything's actual API strings (`name`, `path`,
    `size`, `date_modified`, `date_created`) via `sortMap` in
    `query.go`.
  - Column flags: spec listed `path,size,modified,created`; plan maps
    these to `path_column=1`, `size_column=1`, `date_modified_column=1`,
    `date_created_column=1` via `columnMap`.
  - Path normalization: plan keeps Windows-style paths verbatim,
    explicitly noted in `client.go` comments. POSIX-conversion deferred
    to a future flag.
  - Server probe / version: plan probes via `?j=1&count=0` (an empty
    search returns valid JSON quickly) and parses the `Server` HTTP
    header for the version string.
- **Type consistency:** types and method names that appear in
  multiple tasks (`Query`, `Result`, `ServerInfo`, `Client.Search`,
  `Client.Count`, `Client.Probe`, `ClientError`, `output.Paths`,
  `output.Columns`, `output.JSON`, `config.Load`,
  `config.DefaultConfigPath`, `version.String`) match across tasks.
- **No placeholders:** every code step contains the actual code an
  engineer needs. Test steps include the assertions, not "write tests
  for the above".
