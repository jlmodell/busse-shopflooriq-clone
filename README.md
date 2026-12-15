# busse-shopflooriq-clone

In-house replacement for **Shop Floor IQ** (Device IQ), which stops renewing on
**Jan 16, 2027** and shuts down after a 60-day courtesy period (~mid-March 2027).

Main job: floor stations raise **tickets** (missing parts, missing labels,
jammed/broken equipment, QC, printer problems) into department **queues**;
responders accept, work and close them; unanswered tickets **escalate**;
**Govee** lights act as andons.

See [`docs/SPEC.md`](docs/SPEC.md) for the full feature list and [`docs/STYLE.md`](docs/STYLE.md) for the Busse house style. UI work follows the style guide.

## Layout

| Path | What |
|---|---|
| `server/` | Go + Fiber API, MongoDB, escalation scheduler, Govee client. Ships as one static binary. |
| `tools/sfiq-export/` | Read-only exporter: pulls config + history + Swagger spec out of Shop Floor IQ before shutdown. |
| `docs/` | Spec, the Busse house style ([`docs/STYLE.md`](docs/STYLE.md)), and reference material. |
| `web/` | Next.js 15 / Tailwind / shadcn front end. Dev server rewrites `/api/v1` to the Go API. |

## Windows dev runner

From the repo root:

```
dev            # pull, start Go API (MongoDB from server\.env) + Next.js, open browser
dev -Import    # first time / after a new export: load tools\sfiq-export\export into MongoDB, then start
dev -Mem       # in-memory instead (seeded from the export; resets on restart)
dev -Restart   # stop both, pull, start both
dev -ServerOnly  # restart just the Go server after backend changes
dev -Stop      # stop both
dev -Watch     # start both, then auto-pull every 60 s and restart only what changed
```

## Quick start (server)

```bash
cd server
cp .env.example .env   # edit values
go run ./cmd/sfiq
```

Build a Linux binary for the Proxmox VM:

```bash
cd server
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/sfiq ./cmd/sfiq
```

## Export from Shop Floor IQ (do this before Jan 16, 2027)

```bash
cd tools/sfiq-export
SFIQ_BASE=https://busse.shopflooriq.com SFIQ_USER=... SFIQ_PASS=... go run . -out ./export
```

Writes one JSON file per resource plus `swagger.json`. It only issues GET
requests (plus the login POST).
