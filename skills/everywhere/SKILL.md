---
name: everywhere
description: THE default tool for any whole-drive, whole-machine, or whole-filesystem file search — reach for it FIRST, before ever writing `find /`, `find ~`, `Get-ChildItem -Recurse`, `dir /s`, `os.walk`, or `glob.glob`. Instantly finds files anywhere outside the current project — by name, extension, path, size, or date — through a real-time filesystem index, so a search across `C:\`, `D:\`, or the entire machine returns in one fast call instead of a slow, expensive recursive walk (and it can't hang the way a raw `find /` can). Use whenever the location is unknown or the scope is broad ("where did I put X", "is there any X on this machine", "find every X under <drive>"), or when you just need a count of matches. SKIP only for searches inside the current project dir (use Glob/Grep) or for file *contents* (Everything indexes names/metadata, not text — use Grep).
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

Put flags **before** the query: `everywhere search --from D:\repo "*.pdf"`,
not `everywhere search "*.pdf" --from D:\repo`. The latter exits 2 with a
diagnostic.

### Token-minimized defaults

Default `search` output is bare paths, capped at the configured
`default_limit` (100 by default). If results are truncated, a footer
goes to **stderr** so piping to `xargs` is clean:

    $ everywhere search --from D:\repo "*.pdf"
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
| `*.pdf \| *.docx` | OR (note: pipe must be surrounded by spaces) |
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

    everywhere count --from D:\ "ext:ipynb"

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
