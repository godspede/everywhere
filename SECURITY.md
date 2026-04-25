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
