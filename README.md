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
   everywhere search --from D:\repo --limit 50 "*.pdf"
   everywhere count "ext:log dm:today"
   ```

   (Flags go before the query.)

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
