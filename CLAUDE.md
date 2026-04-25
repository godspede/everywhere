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
everywhere search --limit 5 "*.exe"
everywhere count "ext:txt"
```

(Flags before the query.) Expected:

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
- [ ] `everywhere search --limit 5 "*.exe"` prints up to 5 paths.
- [ ] `everywhere count "ext:txt"` prints an integer.
- [ ] `skills/everywhere/SKILL.md` is installed at `~/.claude/skills/everywhere/SKILL.md` and Claude has been restarted.
