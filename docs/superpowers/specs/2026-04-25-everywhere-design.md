# everywhere — design spec

**Date:** 2026-04-25
**Status:** approved, ready for implementation plan
**Author:** godspede (with brainstorming assistance from Claude)

## Summary

`everywhere` is a small, single-binary Go CLI that wraps voidtools'
[Everything](https://www.voidtools.com/) HTTP server so Claude Code (and
humans) can search the local filesystem fast without writing one-off
shell or Python scripts. The binary is paired with a per-user Claude
Code skill (`skills/everywhere/SKILL.md`) that teaches Claude when to
reach for it instead of `find` / `Get-ChildItem -Recurse` / Python
`os.walk`.

The repository is `github.com/godspede/everywhere`, modeled after
`github.com/godspede/ghosthost`. Releases ship Windows and Linux
binaries via GitHub Actions on tag push.

## Goals

1. Ship a stateless CLI that turns Claude's search needs into a single
   HTTP call against Everything's HTTP server, with token-minimized
   default output.
2. Provide a skill that teaches Claude *when* to use the tool, *when
   not to* (project-relative searches still belong to `Glob` / `Grep`),
   and the relevant Everything search syntax.
3. Match ghosthost's quality bar: tests, CI, signed releases, clear
   docs, polite first-run UX, structured exit codes.

## Non-goals

- No persistent daemon, result cache, or history. Each invocation is
  one HTTP call.
- No replacement of Everything itself. If Everything isn't installed
  and running, the CLI surfaces a structured "go enable it" error and
  exits.
- No macOS release in the initial cut. Everything has no native macOS
  build; the Linux binary covers the "remote Windows host over SSH /
  WSL" use case.
- No GUI, TUI, or interactive mode. CLI only.
- No support for Everything's pre-1.4 HTTP server (which had a
  different response format). 1.4+ only.

## Architecture

Single Go binary, `everywhere`. Stateless: each invocation reads
config, makes one HTTP request to Everything's server, formats stdout,
exits. No daemon, no `data_dir`, no GC.

This is the major divergence from ghosthost — Everything *is* the
server, so we just need a polite client.

### Repo layout

```
everywhere/
├── cmd/everywhere/         # main package, CLI entry point
├── internal/
│   ├── config/             # TOML load/save, default template, path resolution
│   ├── client/             # HTTP client for Everything's API + auth
│   └── output/             # formatters: bare paths, table, JSON
├── skills/everywhere/      # SKILL.md (per-user install target)
├── docs/
│   └── superpowers/specs/  # design specs, this file
├── .github/workflows/      # CI + release builds for windows/linux
├── README.md
├── INSTALL.md
├── CLAUDE.md               # operator checklist for fresh-install setup
├── LICENSE                 # MIT
├── CONTRIBUTING.md
├── SECURITY.md
├── CODE_OF_CONDUCT.md
├── go.mod
└── go.sum
```

### Internal package boundaries

- **`internal/config`** — owns the on-disk config file. One exported
  type `Config`, one `Load(path string) (Config, error)` that handles
  the "write template and exit" first-run case, and a `Path()` helper
  that resolves the OS-default location. Pure data + filesystem; no
  HTTP, no formatting.
- **`internal/client`** — owns talking to Everything's HTTP server.
  One exported type `Client` constructed from a `Config`, with methods
  `Search(ctx, Query) ([]Result, error)`, `Count(ctx, Query) (int,
  error)`, `Probe(ctx) (ServerInfo, error)`. Maps HTTP errors to
  typed `ClientError` values whose `Code()` corresponds to the CLI
  exit codes (4 = unreachable, 5 = auth, 6 = unexpected response).
- **`internal/output`** — owns turning `[]Result` into bytes. Three
  formatters: `Paths(w, results, truncatedBy)`, `Columns(w, results,
  cols)`, `JSON(w, results)`. Pure I/O; no business logic.
- **`cmd/everywhere`** — wiring only. Parses flags, calls
  config/client/output in order, maps `ClientError.Code()` to
  `os.Exit`. No business logic in this layer; that keeps it
  test-light and pushes coverage onto the internal packages where it
  belongs.

These boundaries let the bulk of test coverage live as fast unit and
HTTP-table-driven tests; the `cmd/everywhere` layer gets a thin
end-to-end smoke test against a fake server.

## Configuration

### File location

- Windows: `%APPDATA%\everywhere\config.toml`
- Linux/macOS: `~/.config/everywhere/config.toml`
- Override on any command with `--config <path>`.

### Template (written on first run)

When no config file is found, any command writes this template to the
default location and exits with a friendly error pointing the user at
the path. This is identical to ghosthost's first-run UX.

```toml
# Everything's HTTP server endpoint.
# Default port for Everything is 80; configure your local Everything to match,
# or change `port` here to whatever you set under Tools → Options → HTTP Server.
host     = "127.0.0.1"
port     = 80

# Optional HTTP Basic Auth, if you set them in Everything's HTTP Server settings.
# Leave empty for no auth.
username = ""
password = ""

# Default cap on result count for `everywhere search`. Override per-call with --limit.
default_limit = 100

# Request timeout. Everything is fast; this exists to fail loudly if the server is wedged.
timeout = "5s"
```

### Auth

HTTP Basic Auth when both `username` and `password` are non-empty;
otherwise no `Authorization` header is sent.

Everything's HTTP server does **not** do TLS — credentials and
responses are sent in the clear. The README and CLAUDE.md must call
this out explicitly: if hitting a remote Windows box, front the
endpoint with Tailscale (or another encrypted transport). Don't expose
Everything's HTTP server to the public internet.

### First-run / unreachable-server flow

The CLI exits with structured non-zero on any of:

- Config file missing → exit 3, write template, point user at the path.
- Config file present but malformed (TOML parse error, missing `host`
  or `port`) → exit 3, point user at the broken field.
- HTTP server unreachable (connect refused, DNS failure, timeout) →
  exit 4 with a multi-line message that includes:
  - "Could not reach Everything's HTTP server at `<host>:<port>`."
  - "If Everything isn't running yet: install/start it from
    https://www.voidtools.com/"
  - "If it's running but the HTTP server is off: open Everything →
    Tools → Options → HTTP Server → check 'Enable HTTP server', set
    port to `<port>`, click OK, restart Everything."
  - "If the port is wrong: edit `<config-path>` to match your
    Everything HTTP Server port."
- Auth failure (HTTP 401) → exit 5 with "Everything rejected
  credentials; check `username` and `password` in `<config-path>` and
  the matching fields in Everything's HTTP Server settings."
- Unexpected response (200 but not Everything's JSON shape, or
  unsupported version) → exit 6 with "Got a response from
  `<host>:<port>` but it doesn't look like Everything. Is something
  else listening on that port?"

The skill teaches Claude to surface the message verbatim and not retry
blindly on exit 4 / 5 / 6.

## Command surface

Global flags (apply to all subcommands):

- `--config <path>` — override config file location
- `--json` — structured output (always a JSON array, even for one or
  zero results, matching ghosthost's `--json` contract)
- `--verbose` — extra diagnostic output to stderr
- `--help` — usage

Subcommands:

| Command | Purpose |
|---|---|
| `everywhere search <query> [flags]` | Find files. One match per line by default. |
| `everywhere count <query>` | Print just the integer count. |
| `everywhere status` | Probe the HTTP server. Print `ok` + version, or actionable error. |
| `everywhere config path` | Print the absolute path to the active config file. |

### `search` flags

- `--limit N` — override `default_limit` from config
- `--regex` — treat query as regex (Everything's `regex=1`)
- `--case` — case-sensitive match (default off, matching Everything's GUI default)
- `--sort name|path|size|modified|created` — default `name`
- `--columns path,size,modified,created` — adds tab-separated columns;
  default is path-only
- `--from <dir>` — convenience: prepends `path:<dir>` to the query

### Output

**Default `search` (token-minimized):**

```
$ everywhere search "*.pdf" --from D:\repo
D:\repo\foo\spec.pdf
D:\repo\bar\notes.pdf
D:\repo\baz\old\report.pdf
```

Bare absolute paths, one per line, in sort order. No header. If the
result set was truncated by `--limit`, a single footer line goes to
**stderr** (so callers piping to `xargs` aren't broken):

```
… 423 more matches (use --limit, --count, or --json)
```

**`count`:** prints a single integer to stdout, newline-terminated:

```
$ everywhere count "*.pdf"
1247
```

**`--json` (`search`):** always a JSON array, schema:

```json
[
  {
    "path": "D:\\repo\\foo\\spec.pdf",
    "size": 12345,                    // present iff --columns includes size
    "modified": "2026-04-20T14:32:08Z" // present iff --columns includes modified
  }
]
```

`path` is always present. Other fields appear only when explicitly
requested via `--columns`. This keeps the JSON output predictable and
small.

**`status`:** human-mode prints one line:

```
$ everywhere status
ok — Everything 1.4.1.1024 at 127.0.0.1:8420
```

`--json` mode prints `{"ok": true, "version": "1.4.1.1024", "host": "...", "port": ...}`.
On failure, the same exit-code-4/5/6 messages as above.

## Exit codes

Mirroring ghosthost's discipline:

| Code | Meaning |
|---:|---|
| 0 | success (zero matches is still success) |
| 1 | generic error |
| 2 | usage error (bad flags, malformed regex, conflicting options) |
| 3 | config missing or invalid |
| 4 | HTTP server unreachable — show onboarding message, do not retry |
| 5 | auth failed (HTTP 401) |
| 6 | server returned unexpected response (not Everything, or version mismatch) |

The `4` vs `6` split is deliberate: `4` means "Everything probably
isn't running or the port is wrong" (Claude shows the
enable-HTTP-server instructions); `6` means "we got a response but it
doesn't look like Everything" (Claude shows port-collision
diagnostics).

## Skill (`skills/everywhere/SKILL.md`)

### Scope

**Not** scoped to bridge sessions, unlike ghosthost. Searching the
local filesystem is useful in every Claude Code context — desktop,
CLI, bridge. The skill fires when:

- Claude is about to write a `find` / `Get-ChildItem -Recurse` /
  Python `os.walk` / `glob.glob` / `dir /s` to locate files anywhere
  outside the immediate project working directory
- The user asks where something is on their machine ("where did I put
  that PDF", "find all .ipynb under D:")
- Claude needs a fast count of matching files before committing to a
  search-and-edit strategy

### When NOT to use

- **Project-relative searches inside the cwd.** Use `Glob` / `Grep`
  instead — those are cheaper, sandboxed, work without Everything
  running, and respect `.gitignore`. The skill must be explicit about
  this.
- **Content search.** Everything indexes filenames and metadata, not
  contents. For "find files containing the string `foo`", use `Grep`.
  The skill calls this out.

### Content the skill must teach

1. The Everything search syntax that's actually useful, with worked
   examples: `ext:pdf`, `path:foo`, `size:>1mb`, `dm:thisweek`,
   wildcards (`*.log`, `report-*.pdf`), `!` negation, `|` OR. Pulled
   from Everything's docs and pruned to what Claude will actually
   need.
2. Prefer `count` before `search` when the result set might be huge —
   it's cheaper to ask first.
3. Use `--json` only when structured fields are actually needed, not
   reflexively.
4. Exit-code-to-action mapping, especially the `4` onboarding flow.
5. Remind: project-relative searches still belong to `Glob` / `Grep`.

### Install location

Per-user, identical to ghosthost's pattern:

- Windows: `%USERPROFILE%\.claude\skills\everywhere\SKILL.md`
- macOS/Linux: `~/.claude/skills/everywhere/SKILL.md`

CLAUDE.md includes the install snippet for both shells.

## Testing strategy

Three layers:

1. **Unit tests** for pure logic:
   - Query builder: `Query{Text: "*.pdf", Regex: true, Limit: 50}` →
     correct URL params (`s=*.pdf&regex=1&count=50`).
   - Output formatters: `Paths`, `Columns`, `JSON` against fixed
     `[]Result` inputs, asserting on byte-exact stdout.
   - Config load/save: malformed TOML, missing fields, default
     application, path resolution per OS.
   - Exit-code mapping: `ClientError` → `os.Exit` code.

2. **HTTP integration tests** using `httptest.Server` to mimic
   Everything's JSON response shape. Table-driven across:
   - Happy path (search, count, status)
   - Auth required (401 → exit 5)
   - Connect refused (server closed → exit 4)
   - Slow response (timeout → exit 4)
   - Garbage response (200 with non-Everything body → exit 6)
   - Empty result set → exit 0

3. **CLI end-to-end smoke tests** that build the binary with `go
   build` and run subcommands against the fake server, asserting on
   stdout, stderr, and exit code. Mirrors ghosthost's `cmd/` test
   pattern.

**Not in CI:** any test that requires a real Everything install.
Linux runners don't have it. Manual smoke-test instructions live in
`CLAUDE.md` (mirroring ghosthost's hello-world section).

## Releases

GitHub Actions, `.github/workflows/release.yml`:

- Trigger: tag push matching `v*.*.*`.
- Build matrix: `windows/amd64`, `linux/amd64`, `linux/arm64`.
  Skipping macOS in the initial cut; the Linux binary covers the
  "remote Windows host over SSH or WSL" use case.
- Artifacts:
  - `everywhere-v1.2.3-windows-amd64.zip`
  - `everywhere-v1.2.3-linux-amd64.tar.gz`
  - `everywhere-v1.2.3-linux-arm64.tar.gz`
- Each archive contains the binary + `LICENSE` + `README.md`.
- A second workflow `.github/workflows/ci.yml` runs on every push and
  PR: `go build ./...`, `go test ./...`, `golangci-lint run` on both
  `windows-latest` and `ubuntu-latest`.

## Repo polish (matching ghosthost's bar)

- `README.md` — quickstart, config, security note about plain HTTP and
  Tailscale fronting, link to skill install in CLAUDE.md.
- `INSTALL.md` — `go install` one-liner, prebuilt-release download
  instructions, default config paths.
- `CLAUDE.md` — operator checklist for bringing it up on a fresh
  machine: install Everything, enable HTTP server, install the
  binary, copy the skill, run a hello-world search.
- `LICENSE` — MIT (matching ghosthost).
- `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md` — copied from
  ghosthost and adjusted.

## Open questions for the implementation plan

- **Everything HTTP API quirks.** The exact query parameter names
  (`path_column`, `size_column`, etc.) and JSON response shape need
  to be pinned against Everything's official docs during plan
  authoring. There's also a documented difference between Everything
  1.4 and 1.5 — the implementation plan should pick a minimum
  supported version (likely 1.4.1+) and verify response handling
  works against both if 1.5 is a concern.
- **Sort field names.** Everything's sort values aren't necessarily
  `name|path|size|modified|created` — they may be numeric IDs or
  different strings (`name_ascending`, etc.). The flag values in this
  spec are the user-facing labels; the client layer translates them
  to whatever Everything actually accepts. Resolve during plan.
- **Path normalization.** Everything returns paths in Windows form
  (`D:\foo\bar.pdf`) even when queried from Linux. The default `paths`
  formatter prints them as-is. If a Linux-hosted Claude wants them
  POSIX-ified for piping into other tools, that's a future flag, not
  in v1.
