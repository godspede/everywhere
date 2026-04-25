# Installing everywhere

## Option 1: Prebuilt binaries (recommended)

Download from the
[Releases](https://github.com/godspede/everywhere/releases) page. Each
release ships:

- `everywhere_<version>_windows_amd64.zip`
- `everywhere_<version>_linux_amd64.tar.gz`
- `everywhere_<version>_linux_arm64.tar.gz`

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
