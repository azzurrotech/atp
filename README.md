# atp — Azzurro Technology Ports

**One entry point for every service on your localhost.**

atp is a tiny, dependency-free web platform written in pure Go (standard library only) that sits in front of the services running on your machine. Put the target service's **port number before its URL** and atp answers with an HTTP redirect:

```
http://localhost:8080/3000/api/users?limit=10
        │            │
        │            └── port of the target service
        └── atp's own listen port (configurable)

⇒ 307 Location: http://localhost:3000/api/users?limit=10
```

The path and query string are forwarded verbatim (original percent-encoding preserved).

Built and maintained by **Azzurro Technology Inc.** under the [MIT license](LICENSE).

---

## Features

| Area | What you get |
|---|---|
| **Port-prefixed redirects** | `GET /{port}/{path…}` → redirect to `http://{target_host}:{port}/{path}?{query}`. Status code configurable (301/302/307/308, default 307). |
| **Card-based dashboard** | Server-rendered responsive UI (Go templates + baseline HTML/CSS/JS, embedded in the binary): one card per configured service with name, port badge, description, URL, *Open* and *Copy URL* actions, plus a quick-redirect form with live target preview. No build step, no CDN, dark-mode aware. |
| **JSON API** | `GET /api/v1/services` returns the machine-readable service list. |
| **Self-documenting** | OpenAPI **3.1** specification served at `/openapi.json`, rendered as a card-based reference at `/docs`. No external assets. |
| **Auto-generated config** | On first run atp writes a fully-populated, safe-by-default JSON config to the standard user config directory. The schema is fixed and documented below — edit it, don't reinvent it. |
| **Security defaults** | Port allowlist, self-loop blocking, per-IP rate limiting, strict CSP/HSTS/nosniff/frame-deny headers, CORS origin allowlist, panic recovery, request timeouts. See [Security](#security). |
| **Operability** | `/healthz` and `/readyz` probes, graceful shutdown on SIGINT/SIGTERM, single static binary. |
| **Deployment** | First-class support for Docker, Arch Linux and Ubuntu (systemd unit included). |

## Quickstart

Requires Go ≥ 1.22 (for method/wildcard `net/http` routing).

```sh
# run from the repository root
go run .                 # listens on 127.0.0.1:8080, auto-generates the config

# or build a static binary
go build -trimpath -ldflags "-s -w" -o bin/atp .
./bin/atp                # same as above
./bin/atp -print-config  # print the full default configuration and exit
./bin/atp -config /etc/atp/config.json
```

Then open **http://localhost:8080/** — you'll see a card per configured service. Clicking *Open* on the `Example Web App` card follows `/3000/` → `http://localhost:3000/`.

## Configuration (the specific format)

Config is a single JSON file. If it doesn't exist, atp **generates it automatically** with safe defaults at:

- `$XDG_CONFIG_HOME/atp/config.json`, or
- `~/.config/atp/config.json` (Linux default), or the path given by `-config`.

```jsonc
{
  "listen": "127.0.0.1:8080",        // atp's own bind address (TCP host:port)
  "target_host": "localhost",        // hostname used in redirect Location values
  "redirect_status": 307,            // one of 301, 302, 307, 308
  "services": [                      // rendered as dashboard cards; also feeds the allowlist
    { "name": "My Web App", "port": 3000, "description": "…" },
    { "name": "My API",     "port": 8081 }
  ],
  "security": {
    "allowed_ports": [],            // empty ⇒ derived from services[].port;
                                    // non-empty ⇒ this list is authoritative
    "rate_limit": { "rps": 100, "burst": 200 },   // per-client token bucket
    "headers": {
      "strict_transport_security": "max-age=31536000; includeSubDomains",
      "content_security_policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
      "frame_ancestors": "'none'",   // appended to the CSP if not already present
      "referrer_policy": "no-referrer"
    },
    "cors": { "allowed_origins": ["http://localhost:8080", "http://127.0.0.1:8080"] }
  }
}
```

| Field | Validation |
|---|---|
| `listen` | Must be a TCP `host:port`; unix sockets rejected. |
| `target_host` | Plain hostname only — no scheme, port, spaces or quotes (prevents URL injection into `Location`). |
| `redirect_status` | One of 301, 302, 307, 308. |
| `services[].port` / `security.allowed_ports[]` | Integer in `[1, 65535]`. |
| `security.rate_limit` | `rps > 0`, `burst ≥ 1`. |

The whole file is validated on startup; atp refuses to boot with an invalid config and tells you exactly which rule failed. Omitted fields keep their safe defaults.

## Endpoints

| Method & path | Purpose |
|---|---|
| `GET /` | Card-based dashboard (Go templates). |
| `GET /{port}` | Redirect to `http://{target_host}:{port}/`. |
| `GET /{port}/{path…}` | **The core feature** — redirect, path & query preserved. 403 if the port is not allowed or equals atp's own port; 404 for non-numeric ports; 429 when rate-limited. |
| `GET /api/v1/services` | JSON service list + redirect settings. |
| `GET /docs` | Card-based API reference rendered client-side from the spec. |
| `GET /openapi.json` | OpenAPI 3.1 specification. |
| `GET /healthz`, `GET /readyz` | Liveness / readiness probes. |
| `GET /static/…` | Embedded UI assets (CSS/JS/favicon). |

Full details, schemas and error responses: see the [OpenAPI document](openapi/openapi.json).

## Security

atp is a localhost tool, but it is *redirecting* users to other hosts' ports — so its threat model is open-redirect / SSRF-ish abuse via the browser. Mitigations, all configurable in the security block above:

- **Port allowlist** — only configured ports are reachable; everything else gets a 403 with a JSON error.
- **Self-loop blocking** — redirecting to atp's own listen port is refused (prevents infinite browser redirect loops and self-targeted abuse).
- **Target host pinning** — `target_host` is validated as a bare hostname; the scheme is always `http`, so no `javascript:`, `data:` or cross-host escapes via the path segment.
- **Path fidelity without injection** — only the *escaped* remainder of the request path plus the raw query string are forwarded; nothing else can alter the Location's scheme/host.
- **Rate limiting** — per-client-IP token bucket (`rps`/`burst`), 429 + `Retry-After` when exceeded, bounded memory (idle buckets evicted).
- **Security headers on every response** — strict CSP (no inline scripts/styles; the UI ships real asset files), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, configurable `Referrer-Policy` and HSTS.
- **CORS allowlist** — cross-origin reads of the API only for configured origins; preflight handled explicitly.
- **Robustness** — panic recovery (500, never a crashed process), read/write/idle timeouts on the server, path-traversal guard on the static handler, config file written `0600` / directory `0700`.

See [SECURITY.md](SECURITY.md) for the vulnerability disclosure policy.

## Deployment

### Docker

```sh
docker build -t azzurrotech/atp .
docker run --rm -p 8080:8080 \
  -v atp-config:/config \
  azzurrotech/atp -config /config/atp.json
```

The image is multi-stage (Go builder → minimal alpine runtime), runs as a non-root user, and has a built-in `HEALTHCHECK` against `/healthz`. If no config file exists in the volume, atp falls back to in-memory defaults with a warning — mount a pre-generated config (`./bin/atp -print-config > atp.json`) for production.

### Arch Linux / Ubuntu (systemd)

Both distros use the same unit file from `systemd/atp.service` (with systemd hardening: `NoNewPrivileges`, `ProtectSystem=full`, restricted address families, W^X memory, …).

```sh
# 1. Build & install the binary
go build -trimpath -ldflags "-s -w" -o atp .
sudo install -m 755 atp /usr/local/bin/atp
sudo useradd --system --no-create-home atp || true   # Ubuntu: adduser --system

# 2. Generate the config for the service user
sudo -u atp ./atp -config /home/…/or use XDG defaults -print-config | sudo tee /etc/atp/config.json

# 3. Install & start the unit
cp systemd/atp.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now atp
```

> The unit runs as the dedicated `atp` user with `-config /etc/atp/config.json`; adjust `ProtectHome`/paths if you keep the config elsewhere.

## Testing

Unit tests use only the standard library `testing` package (plus `net/http/httptest`) and cover configuration, rate limiting, redirect building/validation, and the full HTTP surface:

```sh
go test ./...     # or: make test
go vet ./...      # or: make vet
```

## Project layout

```
main.go                     entrypoint, flags, graceful shutdown
internal/config/            config schema, defaults, auto-generation, validation
internal/ratelimit/         per-key token-bucket limiter
internal/redirect/          port validation + target URL building
internal/security/          headers / CORS / rate-limit / panic-recovery middleware
internal/server/            mux wiring, Go templates, embedded static assets
openapi/                    OpenAPI 3.1 document (embedded & served)
systemd/atp.service         systemd unit (Arch & Ubuntu)
Dockerfile                  multi-stage container build
```

## License

Copyright (c) 2026 Azzurro Technology Inc. — [MIT](LICENSE).
