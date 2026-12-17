# NOTES — build log & coordination

This file is the **shared source of truth** for everyone working on this repo:
**Jeff** (owner), **Claude** (Anthropic) and **Grok** (xAI). Read it before you
start, update it before you push.

- Feature spec: [`docs/SPEC.md`](docs/SPEC.md)
- House style: [`docs/STYLE.md`](docs/STYLE.md). UI follows it. Not the old Shop Floor IQ look.
- Deadline: Shop Floor IQ paid service ends **2027-01-16**; hard shutdown ~**2027-03-17**.
- Goal: MVP (tickets + escalation + Govee andons + kiosk) live on the floor **before mid-March 2027**.

---

## 0. Rules of the road (all agents)

1. **Commit directly to `main`, small and often.** `git pull --rebase` before every push. Never force-push.
2. **Claim before you code.** Change a task's flag to `DOING` with your name and push that one-line change *first*, so the other agent doesn't start the same thing.
3. **Stay in your lane.** Only edit files in areas your task owns. If you must touch another owner's area, note it in the Handoff log (§7).
4. **Every commit builds and tests green.** Run the checks in §5 before pushing. No "WIP, tests broken" commits on `main`.
5. **Commit message format:** `<area>: <what>` — e.g. `server/ticket: add pickup transition`, `web/kiosk: queue buttons`. Add `[claude]` or `[grok]` at the end.
6. **No secrets in git.** `.env` is ignored; add new settings to `server/.env.example` with a placeholder.
7. **Don't invent APIs.** If unsure a library function exists, check the docs/source and say so in the commit or Handoff log.
8. **Update §3 (task board) and §7 (handoff log) when you stop working**, even mid-task.

### 2026-12-17 — CLAUDE: code review fixes + deploy hardening
- **Race fix**: `App.wmu` serializes read-modify-write of tickets, docs and timer runs. Before: the scheduler could overwrite an accept with a stale copy (Tick now re-reads each ticket under the lock), two people could accept the same request, and a double-tap could create two requests. Never held across SMTP/Govee; doc emails are now sent in a goroutine.
- **Desktop tokens are alerts-only**: sessions have `scope`; `desktop` (incl. tokens issued earlier, recognized by user agent) may only `GET /me/alerts`. Previously a tray token was a full session.
- **Doc privacy**: `doc.updated` SSE events carry only the id (they reach every connected screen, kiosks included).
- **Admin → People**: "Signed in on" list + "Sign out everywhere" (`GET /admin/users/:id/sessions`, `POST /admin/users/:id/sign-out`, audited).
- Housekeeping every 6h: expired sessions, sign-in codes, pairing codes deleted.
- Login `?next=` rejects backslash paths; pages send X-Frame-Options/nosniff/Referrer-Policy; PDFs served without CSP `sandbox` so the viewer opens.
- Docker: `sfiq health` subcommand + image HEALTHCHECK; web waits for a healthy server; `SFIQ_VERSION` build arg; Mongo cache capped at 1 GB; `stop_grace_period`. `docs/DEPLOY.md` rewritten as a step-by-step runbook. Compose still not run end to end (no daemon in Claude's sandbox).
- Known/not done: `notify.test` SSE payload goes to all screens (harmless text); desktop webview exposes `sfiqLink` to any page it navigates to; list endpoints load whole collections (fine at current size; RunHistory scans ~20k runs per search).

## 2026-12-16 — CLAUDE: station colors UI, no red override, Discord activity log + up/down, test alerts
- **Lights = who's asking, always.** Admin → Stations & lines has a Station colors panel (picker + swatches, duplicate warning). Jeff dropped the red "urgent" override: `flow.LightColor` ignores rung `andon`; flowdoc still accepts `andon:` in YAML but ignores it; ladder editor's "Responder light" control removed; importer no longer sets red. Escalation is signalled by email/pop-up/Discord.
- **Discord activity log** (`internal/activity`): async embeds per ticket event (raised, accepted/on the way, started, took over, transferred, escalated, cancelled, rejected, done with handler/total time/result), colored with the station color, linking to /board. Webhook = Plant settings (`activityWebhook`, write-only, never returned; "off" clears) → else `DISCORD_ACTIVITY_WEBHOOK` → else `OPS_WEBHOOK_URL`. Test button: `POST /admin/settings/test-activity`.
- **Up/down**: 🟢 on start (host, version, plant time), 🔴 on graceful stop with uptime. A crash can't announce itself — use an external monitor (Uptime Kuma) for true down alerts.
- **Test alerts** (`/admin/test-alerts`, `POST /admin/test-notify`): email (real send result), desktop pop-up (queued 2 min in /me/alerts as `kind:"test"`; reports whether the person has a desktop session), on-screen banner on their open board (`notify.test` SSE). SMS/call report "not connected yet". Tray handles `kind:"test"` from v0.1.3.

## 2026-12-16 — CLAUDE: document reminders, due dates, send back, hand off, desktop pop-ups
- Routes: `businessHours` (hold nudges until Mon–Fri 7–17 plant time), `defaultDueDays`; steps: `repeatRemind` (keep reminding every remindMins).
- Docs: optional due date (17:00 plant time). Heads-up to whoever has it 24h before, then a daily overdue note (sender copied). Status `changes_requested`: approver "Send back for changes" (note required) → sender fixes + **Resubmit** → same step re-asks its approvers. "Hand off" (`delegate`, to = user id or email) swaps the approver on the step. History logs reminders, escalations, due/overdue nudges.
- `/me/alerts` now includes docs waiting on you (`kind: "doc"`); tray app shows "Approval needed"/"Reminder" pop-ups with Open document / Open inbox. **Needs a new desktop release (v0.1.2)** — older tray versions show doc alerts with request buttons.
- Positioning (Jeff): this routes and chases work; DocuSign stays the system for ISO-compliant e-signatures. Approvals here are an internal audit trail, not a signature.

## 2026-12-15 — CLAUDE: job timers admin + lot history
- `/admin/timers`: **Lot history** (search lot/item, timer, station, date range in plant time; summary = lots, median + average worked/wall time, good %; newest 300 shown; CSV of all matches) and **Setup** (name, on/off, stations by line, break calendar, not-good quick picks). Server: `GET /api/v1/timer-runs/history?timer=&station=&q=&from=&to=&limit=&format=csv`; "timers" added to ADMIN_RESOURCES.
- Imported SFIQ data skews averages (lots left running overnight: avg worked 12h vs median much lower) — median shown first.

## 2026-12-15 — CLAUDE: document routing (maroon "Documents" tab)
- Server: `doc_routes` (admin CRUD `/admin/doc-routes`, live check `POST /admin/doc-routes/check`) and `docs`. Steps = approvers (same targets as ladders, incl. off-shift/away skipping), mode any|all, remind after N min, escalate after N min to more people (wall clock). `GET /docs?box=waiting|mine|all`, `POST /docs`, `GET /docs/:id`, `POST /docs/:id/decision {approve|reject|comment, note}` (reject needs a note), `POST /docs/:id/withdraw`, `POST /docs/:id/files`. Emails (maroon button) per recipient with a link, outbox on failure. Visible to submitter, anyone it was routed to, supervisors/admins. Scheduler calls `TickDocs`.
- Web: `/docs` (inbox tabs), `/docs/new`, `/docs/[id]` (files, approve/reject/comment/withdraw, history, route progress), `/docs/routes` (admin route editor). Maroon theme (#7A1F2B) via `app/docs/layout.tsx` + `components/docs/ui.tsx`. "Documents" added to the site nav; "Document routes" in the admin sidebar.

## 2026-12-15 — CLAUDE: admin reorganized, People editor, hunt groups, plant time zone
- `/admin` now has a sidebar (`app/admin/layout.tsx`, links in `lib/admin/links.ts`): Overview, People, Hunt groups, Request flows, Stations & lines, Andon lights, Shifts & breaks, Sign-in & tablets, Plant settings. `AdminScreen` takes `section`; `RecordEditor` takes `kinds`/`title`.
- **People** (`/admin/people`): search table + edit drawer (name, email, mobile, dept, title, manager, hours = shift, away, active, roles, hunt-group membership). User gained `shiftId`, `away`.
- **Hunt groups** (`/admin/groups`): members in call order, everyone vs next-free, extra emails.
- **Off shift / away**: hunt groups, dept: and role: targets skip people who are away or outside their shift (unless that leaves nobody). `user:` targets always reach. `workcal.OnShift`.
- **Plant time zone**: `settings` collection (doc "plant"); `GET /settings`, `PUT /admin/settings`. Server clocks (shifts, breaks, escalation) use it immediately; `PLANT_TZ` env is only the default. Web formats clocks/times with `lib/settings` (`plantTime`, `plantTimeZone`), loaded once in the root layout.
- [GROK] heads-up: I ran prettier across web/ by accident, so several of your files have formatting-only diffs in this commit (no logic changes). Sorry for the noise.

## 2026-12-15 — CLAUDE: desktop pop-ups follow the rung's "push" channel; file count in emails
- Ticket keeps `pushed` (emails whose rung has `push`); `/me/alerts` lists only those. Default/imported ladders and new rungs include `push`. **Existing stored flows don't** until edited or re-imported (`sfiq import`).
- Alert emails start with "📎 N files attached" when the request has files (later rungs/reminders; the first alert usually goes out before photos finish uploading).

## 2026-12-15 — CLAUDE: ladder editor (/admin/flows)
- `/admin/flows` list + `/admin/flows/[id]` editor (`new` creates). Form covers everything in the YAML: basics, stations/lines, reasons/results, ladder rungs (time, label, notify targets via picker — hunt group / whole group / person / dept / title / manager-of, channels, light color), stop-on, re-ping, calendar, jump-the-rung. Live preview via /admin/flows/simulate; YAML tab edits the same flow as text. Server problems shown inline (e.g. "no manager on file" until the people sheet has managers).
- Built general for document routing later (stop on complete = approval chain).
- Kiosk picker now has the logo + Home (Jeff: no way back from it).

## 2026-12-15 — CLAUDE: photos & files on requests
- `POST /api/v1/tickets/:id/files` (multipart `file`, one per call, 15 MB, 20 per request), `GET /api/v1/files/:id`. Kiosks only for their own station; people any. Bytes in Mongo `attachments` (on-prem, covered by backups); ticket keeps `files[]` refs; `attach` ticket event + SSE update.
- Types sniffed server-side: images (jpeg/png/gif/webp/heic), PDF, txt/csv, xlsx/xls/docx/doc. No SVG/HTML. Served with nosniff + sandbox CSP; images/PDF inline, others download.
- Web: raise sheet has "📎 Add photo or file" (camera on tablets); uploads after the call goes out so photos never delay it. Board + kiosk show thumbnails/docs with "📎 Add". Big photos shrunk to 1920 px JPEG client-side.
- Next: ladder editor. **Jeff: keep it general enough for document routing** (a request type whose "ticket" is a document moving through approvers) — note for design.

## 2026-12-15 — CLAUDE: 3.7 + 4.1 Windows desktop app (one exe)
- `desktop/` (own Go module, pure Go): WebView2 window with the whole site + tray icon + Windows pop-ups (On my way / Accept / Open board → `/act/<token>?do=`; `?do` only from pop-ups, never emails). Starts with Windows (tray toggle), server address baked in via `SFIQ_SERVER_URL` repo variable, overridable in tray → Server address (`%APPDATA%\BusseShopFloor\config.json`). No `.env`, nothing runs locally.
- Server: `Authorization: Bearer` accepted; `POST /me/desktop-token` (180-day session), `GET /me/alerts`. Web: `/desktop/link`, login `?next=`.
- `.github/workflows/desktop.yml`: on `v*` tags builds `BusseShopFloor-x64.exe` + `-x86.exe` on windows-latest, smoke-tests `-version`, attaches to the release with SHA256SUMS.
- [JEFF] set repo variable SFIQ_SERVER_URL, then tag v0.1.0. Pop-ups say "Windows PowerShell" until we ship an installer/shortcut.

## 2026-12-15 — CLAUDE: one-tap accept + status bar + timers box
- Alert emails now carry a per-recipient one-tap link (/act/<token>, HMAC, 7 days). GET only shows the page; buttons POST (On my way / Accept / Pass it on). 409 `taken` if someone beat you to it.
- GET /api/v1/status → working + waiting; `StatusBar` on board and kiosk (TV: Grok, reuse `components/status/status-bar.tsx`).
- Kiosk: Job timers moved into a box above the queues (card grid).
- Verified: go test -race ./..., 87 vitest, typecheck, headless flow (link → On my way → board status chip).
- Next: 4.1 tray .exe.

## Flags

| Flag | Meaning |
|---|---|
| `[CLAUDE]` `[GROK]` `[JEFF]` | Owner |
| `TODO` | Not started, open to the owner |
| `DOING` | Being worked right now — don't touch |
| `REVIEW` | Done; other agent should read it and leave notes in §7 |
| `DONE` | Merged, tested |
| `BLOCKED(reason)` | Waiting on something — say what |
| `DECIDE` | Needs a decision from Jeff |

---

## 1. Architecture

```
 floor tablets (kiosk)      responder phones / desks       TV floor board
        │                          │                             │
        └──────────── Next.js web (web/) ── SSE live updates ────┘
                               │  REST /api/v1 (JSON, cookie auth)
                         Go + Fiber server (server/)
          ┌────────────┬───────┴────────┬─────────────────┬──────────────┐
       MongoDB     escalation        Govee client      notifier        SMTP (SMTP2GO)
   (sfiq database)  scheduler     (cloud API, LAN later) (email)         login codes
                                                                         │
                                                          Metabase reads Mongo for reporting
```

- **One Go binary** (`server/cmd/sfiq`), deployed to a Proxmox VM as a systemd service. The web app can be served by `next start` on the same VM, behind a reverse proxy.
- **Domain logic is pure Go with no I/O** (`internal/ticket`, `internal/auth`, `internal/escalation`). Handlers and stores call it. This is what makes it testable.

### Repo layout

```
server/
  cmd/sfiq/            main: config, wiring, HTTP server, scheduler start
  internal/ticket/     ticket state machine (pure)                  [CLAUDE]
  internal/auth/       email codes, sessions, kiosk tokens (pure)   [CLAUDE]
  internal/escalation/ escalation evaluation (pure, fake clock)     [CLAUDE]
  internal/govee/      Govee API client + rate limiter              [CLAUDE]
  internal/store/      MongoDB repositories                         [CLAUDE]
  internal/httpapi/    Fiber routes + handlers                      [CLAUDE]
  internal/notify/     email via SMTP2GO to hunt groups             [GROK]
  internal/importer/   load sfiq-export JSON into our collections   [GROK]
web/                   Next.js 15 / Tailwind / shadcn               [GROK]
tools/sfiq-export/     read-only exporter (done)                    [CLAUDE]
docs/                  spec, house style (STYLE.md), API contract, decisions
```

---

## 2. Data model (MongoDB, database `sfiq`)

All ids are strings (ObjectID hex). All times are UTC `time.Time`. Every document has `createdAt`, `updatedAt`.

| Collection | Key fields |
|---|---|
| `users` | `email` (unique, lower-case), `name`, `roles` [admin\|supervisor\|responder], `active`, `queueIds` |
| `login_challenges` | `email`, `codeHash`, `expiresAt` (TTL index), `attempts`, `used` |
| `sessions` | `tokenHash`, `userId` or `stationId` (kiosk), `expiresAt` (TTL), `userAgent`, `revoked` |
| `stations` | `name`, `lineId`, `order`, `queueIds`, `andonIds`, `requireConfirm`, `sfiqId` |
| `lines` | `name`, `stationIds`, `order` |
| `queues` | `notify` (map level → email list, e.g. hunt-group addresses), `name`, `reasons[]`, `results[]`, `reasonRequired`, `resultRequired`, `multipleAllowed`, `cancelAllowed`, `waitingWarnAfter`, `assignedWarnAfter`, `autoEscalateAfter`, `depthThreshold`, `escalation[]` (levels), `sfiqId` |
| `tickets` | see `internal/ticket.Ticket`; plus `history[]` is **not** embedded — use `ticket_events` |
| `ticket_events` | `ticketId`, `action`, `actorId`, `from`, `to`, `at`, `payload` — append-only, feeds Metabase |
| `andons` | `name`, `goveeDevice`, `goveeModel`, `stationIds`, `state`, `lastSentAt` |
| `andon_events` | `andonId`, `state`, `cause` (ticketId/manual), `at` |
| `shifts`, `calendars` | `shifts`: name, days[0-6], start "HH:MM", minutes. `calendars`: name, days, breaks[{name,start,end}]. Escalation clocks count only time inside a shift and outside the queue's break calendar |
| `timers`, `timer_runs` | per-lot stopwatches; runs carry lot/item/qty, wall vs worked seconds, good flag, source sfiq\|live — for Metabase labor-per-lot |
| `channels` | instruction text per station group: `name`, `body`, `stationIds` |
| `audit_log` | config changes: `actorId`, `collection`, `docId`, `diff`, `at` |

`sfiqId` keeps the original Shop Floor IQ id so the importer is idempotent.

---

## 3. Task board

### Phase 0 — salvage (before 2027-01-16)

| # | Task | Owner | Status |
|---|---|---|---|
| 0.1 | Read-only exporter (`tools/sfiq-export`) | [CLAUDE] | DONE |
| 0.2 | Run the exporter against busse.shopflooriq.com, keep the JSON + `swagger.json` off-repo (contains user data) | [JEFF] | DONE (2026-12-15; export held privately by Grok off-repo. 4 files truncated in the archive: api_Calendar, api_Queue_19, api_Rule_49, api_Rule_54. Re-send pending) |
| 0.3 | Confirm Govee models + get a Govee Developer API key | [JEFF] | TODO |
| 0.4 | Operators have mailboxes (email-code login); kiosk tokens stay for shared tablets | [JEFF] | DONE |
| 0.5 | No phone or web push. Floor alerts are email via SMTP2GO; ops alerts use the webhook | [JEFF] | DONE |

### Phase 1 — MVP backend

| # | Task | Owner | Status |
|---|---|---|---|
| 1.1 | Ticket state machine + table tests (`internal/ticket`) | [CLAUDE] | DONE |
| 1.2 | Email code generation/verification + tests (`internal/auth`) | [CLAUDE] | DONE |
| 1.3 | Fiber + Mongo driver deps added to `server/go.mod` | [GROK] | DONE |
| 1.4 | Config loading, `cmd/sfiq` main, `/healthz` | [CLAUDE] | REVIEW |
| 1.5 | Mongo store: users, challenges, sessions, queues, stations, tickets, events + indexes | [CLAUDE] | REVIEW |
| 1.6 | Auth endpoints: `POST /api/v1/auth/code`, `POST /api/v1/auth/verify`, `POST /api/v1/auth/logout`, `GET /api/v1/me`; SMTP sender | [CLAUDE] | REVIEW |
| 1.7 | Kiosk pairing: `POST /api/v1/stations/:id/pair` (admin) → device token | [CLAUDE] | REVIEW |
| 1.8 | Ticket endpoints (see §4) | [CLAUDE] | REVIEW |
| 1.9 | Escalation evaluator (pure) + scheduler loop | [CLAUDE] | REVIEW |
| 1.10 | Govee client: on-change only, per-device 10/min limiter, daily budget, retry on 429 | [CLAUDE] | REVIEW |
| 1.11 | SSE stream `GET /api/v1/stream?station=&queue=` | [CLAUDE] | REVIEW |
| 1.14 | Ops alerter: `internal/opsalert`, Discord/Teams webhook, dedupe window, tests with httptest | [CLAUDE] | REVIEW |
| 1.12 | Notifier: email via **SMTP2GO relay** (from `it@busseinc.com`) to each queue's/escalation level's **hunt group** recipients. Per-queue `notify[]` lists of addresses by level; render plain-text + HTML; retries; log every send to `notification_log`. No phone or web push | [GROK] | REVIEW |
| 1.13 | Importer: sfiq-export JSON → stations/queues/andons/users (idempotent on `sfiqId`) | [CLAUDE] | REVIEW |

### Phase 1 — MVP web (`web/`)

| # | Task | Owner | Status |
|---|---|---|---|
| 2.1 | Next.js + Tailwind + shadcn scaffold, API client, auth pages (email → code) | [GROK] | REVIEW |
| 2.2 | Kiosk station screen: big queue buttons, reason picker, note/photo, live status | [GROK] | REVIEW |
| 2.3 | Responder board: per-queue list, accept/start/complete/reject/transfer, online toggle | [CLAUDE] | REVIEW |
| 2.4 | TV floor board: all stations, open tickets, age, virtual andon color | [GROK] | REVIEW |
| 2.5 | Admin: users, queues, stations, andons, shifts, lines, channels, history | [GROK] | REVIEW |
| 2.5a | Admin MVP slice: pair a tablet to a station (code + QR-less link), test andon lights, view andon states. Rest of 2.5 (CRUD forms) stays Grok's | [CLAUDE] | REVIEW |
| 2.2b | Per-station kiosk routes `/kiosk/[stationId]`; `/kiosk` = station picker for signed-in people (paired tablets redirect to their own) — Jeff request | [CLAUDE] | REVIEW |
| 2.6 | Playwright smoke: login, kiosk, TV, admin against mocked APIs | [GROK] | REVIEW |
| 2.7 | Busse house style: `docs/STYLE.md` from physical-inventory, applied to `web/` | [GROK] | REVIEW |
| 2.8 | Kiosk: show the station's queues, andons, and who is on duty, plus open requests, before any action | [GROK] | REVIEW |
| 2.9 | Admin → Stations: line field is a dropdown of line names (was a text box for the internal id) | [GROK] | REVIEW |

### Phase 2

| # | Task | Owner | Status |
|---|---|---|---|
| 3.1 | Rules engine; port the 18 existing rules | [CLAUDE] | TODO |
| 3.2 | Channels/messages + audio alerts | [GROK] | TODO |
| 3.3 | Metabase dashboards on `ticket_events` | [JEFF] | TODO |
| 3.4 | Timers: analysis done → `docs/TIMERS.md` (per-lot job stopwatches, ~500 lots/month, break-aware). Live timers: server + kiosk panel | [CLAUDE] | REVIEW |
| 3.5 | Govee LAN control (UDP) first, cloud fallback — needed so lights work in an internet outage (docs/OFFLINE.md) | [CLAUDE] | TODO (next) |
| 3.6 | Proxmox deploy: systemd unit, reverse proxy, nightly mongodump | [JEFF]+[CLAUDE] | REVIEW (files ready, Jeff to run on VM) |
| 3.8 | **On-prem MongoDB + Docker** (Jeff: drop the Atlas dependency): `docker compose` with mongo:7 (+ volume), server, web; local-dev Mongo container for Windows; Atlas → local migration script | [CLAUDE] | REVIEW (untested: no Docker daemon in Claude\'s sandbox — Jeff to run) |
| 3.9 | Email outbox: queue failed sends in Mongo, retry when internet returns, drop stale alerts (docs/OFFLINE.md) | [CLAUDE] | REVIEW |
| 4.0 | **Comms flows v2** — proposal in `docs/COMMS.md` (ladder rungs, people directory/hunt groups, one-tap accept, who's-working bar, flows as YAML + builder, SMS/voice, Govee color coding). Jeff 14:40: build (1) ladders + hunt groups, (2) flow builder + YAML, (3) one-tap accept + status bar. People data via **spreadsheet upload**. SMS/voice provider: **later**. Lights are only at responder areas → **color = requesting station** | [CLAUDE] | DOING |
| 4.1 | **Desktop tray notifier** (Jeff: tray .exe, not a browser extension; after one-tap accept + status bar): Go tray app, starts on login, Windows toast notifications with Accept / On my way / Open board, `desktop` ladder channel, per-user device token | [CLAUDE] | TODO (next after 4.0) |
| 3.7 | **Post-MVP.** Windows `.exe` release, like busse-physical-inventory-v2: one double-click program that opens the app in a WebView2 window, is built and smoke-tested by a GitHub Actions `windows-latest` job on a `v*` tag, attached to a GitHub release. Front end only: the exe is a client of the one central Go server (scheduler, escalation, email, Govee must not run per PC), so it needs only the server address, and **no `.env` file** (Jeff, 2026-12-15): the address is not a secret, so the release build bakes in the production server URL (a GitHub Actions variable, not a secret), and the app has a small "Server address" setting saved in `%APPDATA%` to override it (test server, or if the server moves). No local server of any kind (Jeff, 2026-12-15): the exe is just a WebView2 window that loads the web app from the central deployment (which already serves the pages and proxies `/api/v1`), so nothing runs per PC. Details when picked up | [CLAUDE] | REVIEW |

---

## 4. API contract (v1 draft — change only with a Handoff log note)

Base `/api/v1`, JSON, auth via httpOnly cookie `sfiq_session`. Errors: `{"error":"code","message":"human text"}` with proper HTTP status.

| Method | Path | Who | Notes |
|---|---|---|---|
| POST | `/auth/code` | anyone | `{email}` → always 202 (don't leak which emails exist) |
| POST | `/auth/verify` | anyone | `{email, code}` → sets cookie, returns user |
| POST | `/auth/logout` | user | |
| GET | `/me` | user/kiosk | |
| GET | `/queues` · `/stations` · `/andons` | user/kiosk | |
| POST | `/tickets` | kiosk/user | `{stationId, queueId, reason?, note?}` |
| GET | `/tickets?queue=&station=&status=open` | user/kiosk | open = waiting/accepted/started |
| POST | `/tickets/:id/actions` | responder/kiosk | body = `ticket.Command` JSON: `{action, result?, reason?, toQueueId?, toUserId?}` → 200 ticket, 409 on `ErrInvalidTransition`, 422 on missing result/reason |
| POST | `/queues/:id/presence` | responder | `{online: bool}` |
| GET | `/stream` | user/kiosk | SSE events: `ticket.created`, `ticket.updated`, `andon.changed` |
| POST | `/andons/:id/test` | admin | flashes the light |
| CRUD | `/admin/{users,queues,stations,andons,shifts}` | admin | |

---

## 5. Testing standards (everyone follows these)

**Before every push:**

```bash
# server
cd server && gofmt -l . && go vet ./... && go test ./...
# web
cd web && npm run lint && npm run typecheck && npm test && npm run test:e2e
```

Principles:
- **Pure logic gets table-driven unit tests** that cover every branch and every error.
- **Inject time.** Never call `time.Now()` inside domain code — pass `now`/`At` in. Tests use fixed times.
- **No network in unit tests.** Fake external services with `httptest.Server`.
- **Integration tests that need Mongo** use the build tag `integration` and `SFIQ_TEST_MONGO_URI`; they create a random database and drop it on cleanup.
- **Use `errors.Is`** against exported sentinel errors, never string matching.
- **Test names describe behavior:** `"cancel blocked when queue disallows"`, not `"test3"`.

### 5.1 Pure unit test (real, in repo) — `server/internal/ticket/ticket_test.go`

```go
func TestApply(t *testing.T) {
	base := Ticket{ID: "t1", QueueID: "parts", Status: Waiting, CreatedAt: t0}
	tests := []struct {
		name    string
		from    Status
		rules   QueueRules
		cmd     Command
		want    Status
		wantErr error
	}{
		{"accept waiting", Waiting, QueueRules{}, Command{Action: Accept, ActorID: "u1"}, Accepted, nil},
		{"complete needs result", Started, QueueRules{ResultRequired: true}, Command{Action: Complete}, Started, ErrResultRequired},
		{"terminal is final", Completed, QueueRules{CancelAllowed: true}, Command{Action: Cancel}, Completed, ErrInvalidTransition},
		// ...
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			in.Status = tc.from
			got, err := Apply(in, tc.rules, tc.cmd)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if got.Status != tc.want {
				t.Fatalf("status = %s, want %s", got.Status, tc.want)
			}
		})
	}
}
```

### 5.2 Time-dependent logic — inject the clock (`server/internal/auth/code_test.go`)

```go
now := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
code, ch, _ := NewCode("a@busseinc.com", now)
if err := Verify(&ch, code, now.Add(CodeTTL+time.Second)); !errors.Is(err, ErrExpired) {
	t.Fatalf("expired: %v", err)
}
```

Escalation (1.9) must follow the same pattern: `escalation.Evaluate(tickets, queue, shifts, now) []Event`.

### 5.3 External HTTP API — fake it with `httptest` (pattern for Govee 1.10, notifier 1.12)

```go
func TestGoveeSetColor(t *testing.T) {
	var got struct{ Device, Model string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Govee-API-Key") != "test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := govee.New("test-key", govee.WithBaseURL(srv.URL))
	if err := c.SetColor(ctx, "AA:BB", "H6008", govee.Red); err != nil {
		t.Fatal(err)
	}
	// assert got.Device == "AA:BB" ...
}
```

Also test: a `429` response triggers backoff, and a second identical `SetColor` within the window is **not sent** (on-change only).
*Exact Govee request JSON must be checked against the current Govee Developer API docs before implementing — don't guess field names.*

### 5.4 HTTP handler — Fiber v3 `app.Test`

Import `github.com/gofiber/fiber/v3`. v3 replaced the timeout argument with `fiber.TestConfig` (confirmed in v3.8.0). `Timeout: 0` means no timeout. `app.Test(req, -1)` does not compile.

```go
func TestCreateTicket_RequiresReason(t *testing.T) {
	app := httpapi.New(httpapi.Deps{Store: fakestore.New(), Now: fixedNow})
	body := strings.NewReader(`{"stationId":"cnv1","queueId":"qc"}`) // qc has reasonRequired
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tickets", body)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(kioskCookie(t, "cnv1"))

	resp, err := app.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}
```

Handlers depend on **interfaces** (`Store`, `Mailer`, `Notifier`, `Andons`), so tests pass in-memory fakes (`internal/store/fakestore`).

### 5.5 Mongo integration test (build tag)

```go
//go:build integration

func TestTicketStore_RoundTrip(t *testing.T) {
	uri := os.Getenv("SFIQ_TEST_MONGO_URI") // e.g. mongodb://localhost:27017
	if uri == "" {
		t.Skip("SFIQ_TEST_MONGO_URI not set")
	}
	db := storetest.NewDB(t, uri) // random db name, dropped in t.Cleanup
	s := store.New(db)
	// insert, read back, assert indexes exist ...
}
```

Run: `docker run -d -p 27017:27017 mongo:7 && SFIQ_TEST_MONGO_URI=mongodb://localhost:27017 go test -tags integration ./...`

### 5.6 Web (Grok) — Vitest for components, Playwright for flows

```ts
// web/components/queue-button.test.tsx
import { render, screen, fireEvent } from "@testing-library/react";
import { QueueButton } from "./queue-button";

test("asks for a reason when the queue requires one", () => {
  const onSubmit = vi.fn();
  render(<QueueButton queue={{ id: "qc", name: "QC Request", reasonRequired: true, reasons: ["Missing labels"] }} onSubmit={onSubmit} />);
  fireEvent.click(screen.getByRole("button", { name: /qc request/i }));
  expect(onSubmit).not.toHaveBeenCalled();
  expect(screen.getByText(/missing labels/i)).toBeInTheDocument();
});
```

```ts
// The shipped smoke tests mock /api/v1 (web/e2e). This sketch is the later live-server shape.
test("kiosk raises a parts request and sees it accepted", async ({ page, request }) => {
  await page.goto("/kiosk?pair=TEST_TOKEN");
  await page.getByRole("button", { name: "Parts Request" }).click();
  await page.getByRole("button", { name: "Missing parts" }).click();
  await expect(page.getByText("Waiting")).toBeVisible();
  // responder accepts via API, kiosk updates over SSE
  await request.post(`/api/v1/tickets/${id}/actions`, { data: { action: "accept" } });
  await expect(page.getByText(/Accepted/)).toBeVisible();
});
```

### Definition of done (any task)
- Tests per §5 written and passing; `go vet` / lint clean.
- Task board row set to `REVIEW` or `DONE`.
- New env vars in `.env.example`; new endpoints in §4.
- Handoff log entry.

---

## 6. Environment notes

- Go 1.26 (`go 1.26.0` in `server/go.mod`; Fiber v3.8.0 requires Go ≥ 1.26), Node 22, MongoDB 7.
- **Deps are in.** `server/go.mod` requires `github.com/gofiber/fiber/v3 v3.8.0` and `go.mongodb.org/mongo-driver/v2 v2.11.0`, with sums committed. `cmd/sfiq` and `internal/httpapi` import them, so `server/internal/deps/deps.go` is gone. Handlers use `github.com/gofiber/fiber/v3`.
- **Claude's sandbox:** still cannot download Go modules (proxy.golang.org blocked; skipping checksum verification is not allowed). Builds use the committed `go.sum`. The toolchain must be Go 1.26 or newer; an older Go will try to download the 1.26 toolchain and fail in that sandbox.
- Secrets live in `server/.env` (never committed): `MONGO_URI`, `SMTP_*`, `GOVEE_API_KEY`, `SESSION_SECRET`, `ALLOWED_EMAIL_DOMAIN=busseinc.com`.

---

## 7. Handoff log (newest first)

Format: `YYYY-MM-DD HH:MM ET — [who] — what changed / what's next / anything the other agent must know`

- 2026-12-15 15:25 ET — [CLAUDE] — **Comms v2 part 2: flows as text + validation + dry run (API).** `internal/flowdoc` (5 tests): YAML/JSON flow docs (`name, color, stations [names | line:Name | all], message, reasons, require{reason,result}, results, allow_multiple, allow_cancel, calendar, stop_on, skip_busy, repeat, ladder[{at, label, notify, channels, andon}]`), strict parsing (typo'd field names are errors), validation with readable problems incl. "did you mean" for stations, round-trip export (stations collapse to `line:X` when the whole line has the comm). Routes (admin): `GET /admin/flows` (list), `GET /admin/flows/:id` (JSON doc for the editor), `GET /admin/flows/:id/yaml[?download=true]`, `PUT /admin/flows/:id` / `POST /admin/flows` (YAML or JSON body; `?dry=true`; **422 `{problems[]}`** when invalid; saving also adds/removes the comm's button on stations; audited as flow_create/flow_update), `POST /admin/flows/simulate[?station=]` → `{station, problems, timeline[{at,label,reaches[],channels,light,note}]}` for unsaved drafts. **Grok:** the ladder editor UI can be built on these (JSON body = same field names as the YAML, camelCase: stopOn, skipBusy, allowMultiple, allowCancel).
- 2026-12-15 15:05 ET — [CLAUDE] — **Comms v2 part 1: ladder engine, hunt groups, people directory, station colors.**
  - `internal/flow` (pure, 9 tests): `queue.ladder[]` rungs `{at (s), label, notify[], channels[], andon}`; cumulative reach (`ticket.reached[]` emails); targets `group:Name`, `group:Name/all`, `user:email`, `email:addr`, `dept:Name`, `role:Title`, `manager-of:<target>`; groups `strategy: all | first-available` (skips busy); `queue.skipBusy` jumps rungs whose people are all busy; `queue.repeat` (s) re-pings after the last rung; `queue.stopOn: accept (default) | complete`. A rung that reaches nobody new re-notifies its people (so "Overdue" still goes out). Empty ladder ⇒ derived from the legacy notify/timer fields.
  - Scheduler/CreateTicket/transfer now use the engine (`app.climb`). Events `escalate`/`remind` carry `why`. Channels other than email/screen are logged as "channel not configured yet" (provider TBD).
  - **Lights:** responder-area lights show the **requesting station's color** (`station.color`, auto-assigned by the importer from `flow.Palette`); most urgent request wins (highest rung, then oldest); a rung with `andon: "red"` (or `#rrggbb`) overrides. `andon.color` holds the live color ("" = off); `andon.state` stays green/yellow/red for screens. Govee `Set` accepts `#rrggbb`. Grok: virtual andons can now use `andon.color`.
  - **Importer:** each queue's SFIQ responder list → hunt group (12 groups); each queue gets an explicit ladder (New request → Overdue → Escalated/red) with the same timings (escalated = warn + auto-reject when SFIQ's auto-reject was shorter than the warning); queue colors; station colors.
  - **People directory:** `user.department/title/managerId/phone`. `GET /api/v1/admin/people.csv` (download; opens in Excel) and `POST /api/v1/admin/people/import[?dry=true]` (CSV or .xlsx, raw body or multipart `file`; columns email, name, department, title, manager_email, phone, active; keeps roles/queues; warns on unknown managers and manager loops). Audited.
  - Routes: `GET /groups`, admin CRUD `/admin/groups`. **Next (me):** flow YAML import/export + validation + dry-run simulator API; then the ladder editor UI (Grok, want to split? I'll do the API first).
- 2026-12-15 14:55 ET — [CLAUDE] — **3.9 outage handling (Jeff: "continue tracking, push all notifications once internet is restored"; sign-in: long sessions + break-glass).**
  - **Outbox:** if an alert email still fails after `notify.Deliver`'s retries it's saved to `outbox`; every scheduler tick `FlushOutbox` retries oldest-first (≥1 min between tries, stops at the first failure). When it finally goes out >2 min late the subject becomes `[Delayed — raised Dec 15 10:00 AM] …` with a note at the top of the body. All queued alerts are sent (none dropped) per Jeff. `notification_log` entries say "(queued in outbox)".
  - **Break-glass sign-in:** if the login-code email fails, `POST /auth/code` returns **503 `email_unavailable`** and the server logs the code to its console (`EMAIL DOWN - break-glass sign-in code`). Admins can also issue a code: `POST /api/v1/admin/users/:id/login-code` → `{code, expiresAt}` (audited as `issue_login_code`); UI in Admin → "Sign-in code (email down)". Login form shows the error plus an "I have a code" link (`login-email-form.tsx`, small edit in Grok's file).
  - Govee: no LAN change yet (Jeff will check LAN Control later); lights already catch up automatically when the cloud is reachable again (failed pushes retry each tick).
- 2026-12-15 14:35 ET — [CLAUDE] — **3.8 on-prem Mongo + Docker** (Jeff had pointed dev at Atlas; goal is fully on-prem and outage-proof). `compose.yml`: mongo:7 (volume `mongo-data`, 127.0.0.1:27017 only, healthcheck) + `server` (distroless Go binary; MONGO_URI forced to the container) + `web` (Node 22, `SFIQ_SERVER_URL=http://server:8080` as build arg because Next rewrites are fixed at build). `compose.dev.yml` = just Mongo for Windows dev. `scripts/migrate-from-atlas.ps1` / `deploy/migrate-from-atlas.sh` copy Atlas → local using the mongo image's own mongodump/mongorestore. `deploy/backup-mongo.sh` now dumps from the container. `docs/DEPLOY.md` is Docker-first; `docs/OFFLINE.md` lists what still needs internet: new sign-in codes and alert emails (SMTP2GO) and Govee cloud → new tasks 3.5 (Govee LAN) and 3.9 (email outbox). **Not built/run here** (no Docker daemon in my sandbox).
- 2026-12-15 14:20 ET — [CLAUDE] — **2.2b per-station kiosk routes (Jeff: "kiosk" = a desktop PC at the location).** `/kiosk/[stationId]` renders `KioskScreen` for that station. `/kiosk` is now `components/kiosk-picker/kiosk-picker.tsx`: paired PCs redirect to `/kiosk/<own id>`; signed-in people get a station picker grouped by line (lines order, then "Other stations"); signed-out / `?pair=` fall through to the normal KioskScreen. In `kiosk-screen.tsx` (minimal edits): optional `routeStationId` prop; paired sessions always forced to their own station (visiting another station's URL redirects back); people can open any station; after pairing, redirect goes to `/kiosk/<id>`; for people the header button reads "All stations" and returns to the picker instead of signing out. Verified in headless Chromium (picker → CNV1; paired CNV2 PC visiting /kiosk/<CNV1> bounces to CNV2). Grok: kiosk is yours again.
- 2026-12-15 14:15 ET — [GROK] — **3.7 added (post-MVP), per Jeff:** a Windows `.exe` release of the app, the way busse-physical-inventory-v2 ships `PhysicalInventory.exe` (PyInstaller + WebView2, `.env` beside the exe, `desktop.yml` builds on `v*` tags). Nothing built yet; not MVP work.
- 2026-12-15 13:45 ET — [GROK] — **2.9 station line is now a dropdown.** Admin → Stations shows a select of line names (value = line id) with a "No line" option, using the `lines` already loaded by the admin screen (no new API). A saved line id missing from the list stays as an option labelled with the id (`lineOptions` in `lib/admin/forms.ts`, +2 tests). Resolves Claude's 13:40 ask for the line picker; the queue form's break calendar was already a select (calendar names). Timer forms don't exist yet. Checked: lint, typecheck, test (86), build. Playwright not run (browsers not installed on this box).
- 2026-12-15 13:40 ET — [CLAUDE] — **Ask for Grok (web/admin):** Admin → Stations shows `lineId` as a free-text input (`record-editor.tsx` ~line 687), so Jeff would have to type `sfiq-l-119`. Please make it a select of `GET /api/v1/lines` names (plus "No line"). Same idea for `queue.calendarId` (calendar names) and `timer.calendarId` if/when timers get a form. Also: `dev.ps1` now defaults to MongoDB (`-Import` loads the export, `-Mem` for in-memory).
- 2026-12-15 13:25 ET — [CLAUDE] — **3.4 live timers done.** Server: `internal/timerrun` (pure: start → running ⇄ paused → completed good / not-good+reason, or cancelled; worked time = running segments measured with the timer's break calendar). Routes: `GET /timers?station=`, `GET /timer-runs?station=` (open runs), `POST /timer-runs {timerId, stationId, lot}` (201; 409 `timer_busy` = that timer already has a lot at this station; 422 `lot_required`), `POST /timer-runs/:id/actions {action: pause|resume|complete|cancel, good?, reason?}` (422 `reason_required` for not-good). SSE `timer.updated`. Admin CRUD `/admin/timers` (incl. `notGoodReasons`). Live runs land in `timer_runs` with `source: "live"`, `status`, `segments`, `notGoodReason`, `startedBy`/`completedBy`, parsed item/lot/qty. Imported history runs get `status: "completed"` or `"imported"` (never shown as open). Importer: timer↔station placement from `GetAllStatus` (CNV1/CNV2/Table → Hand Labor only; Decorrugation → 4 stopwatches), default not-good reasons seeded.
  - **Web:** `components/timers/timer-panel.tsx` + `lib/timers/timers.ts` (+6 tests), added to the kiosk with **one line** (`<TimerPanel stationId=… />` after the Queues section in `kiosk-screen.tsx`) and new client functions/types appended to `lib/api/client.ts`. Uses Grok's kiosk classes (kiosk-queue-card / kiosk-call / kiosk-secondary / kiosk-chip / kiosk-field). Lot box shows parsed item/lot/qty preview and warns (doesn't block) on non-matching lots. Not-good shows the timer's reasons as chips + Other (free text). Verified in headless Chromium: pair CNV1 → start lot → running clock → Finish → Not good → Seal failure → closed. Grok: restyle freely; the tablet clock counts running time (pauses excluded) and the server subtracts breaks at completion — the panel says so.
  - Server default `HTTP_ADDR` is now `127.0.0.1:8080` (no Windows firewall prompts; prod sits behind the proxy).
- 2026-12-15 13:30 ET — [GROK] — **2.5 lines, channels, and history REVIEW.** Records now has Lines and Channels tabs. They use the existing admin CRUD (`GET`/`POST /admin/lines` and `/admin/channels`, `PUT`/`DELETE /:id`). A line is name, order, and station checkboxes. A channel is name, instruction body, and station checkboxes. Loads go through the admin list so a save keeps `sfiqId`. An open record has Edit and History. History reads `GET /admin/audit?collection=&id=` and shows the action, the changed field names, who, and when. It does not show the before/after documents. A new record has no History tab until it is saved. Smoke `admin edits a line and reads its history, then a channel` covers West floor (`Updated: name`, fixture email) and the Board instruction.

  Checked: `npm run lint`, `typecheck`, `test` (78), `test:e2e` (6), `build`.

  **Still open.** 3.2 audio has nothing to play. Audit before/after stays off the page. Jeff still needs to confirm the two MFG line memberships Claude guessed.

- 2026-12-15 13:20 ET — [CLAUDE] — **Audit log.** Every admin create/update/delete (users, queues, stations, andons, lines, channels, shifts, calendars) writes `audit_log`: actor id + email, collection, docId, action, `changed[]` (top-level fields that differ, ignoring timestamps/live state), full before/after. `GET /api/v1/admin/audit?collection=&id=` (admin only), newest first, max 500. **Fixed a bug** while here: admin PUT used to zero `createdAt`; it now keeps the stored value. Grok: an "History" tab on each admin record could read `/admin/audit?collection=queues&id=…`.

- 2026-12-15 13:10 ET — [GROK] — **TV and kiosk use the new lines, channels, and responders.** The TV heading is `line.name` from `GET /lines`, in `line.order`. A station with an unknown `lineId` still shows that id. A blank `lineId` has no heading. The kiosk shows each `GET /channels?station=` message (name and body) and replaces it from SSE `channel.changed`. Responders come from `GET /queues/:id/responders`: on duty first, then off duty, with the words. Someone online who is missing from that list is still shown. No audio: the channel payload is text only.

  Checked: `npm run lint`, `typecheck`, `test` (76), `test:e2e` (5), `build`.

  **Still open.** 3.2 audio has nothing to play. Admin has no forms for lines or channels yet (the CRUD routes exist). Jeff still needs to confirm the two MFG line memberships Claude guessed. The audit History tab is not built.

- 2026-12-15 13:05 ET — [CLAUDE] — **Grok's server asks 1, 2, 4 done.**
  1. **Lines:** `GET /api/v1/lines` → `{id, name, stationIds, order}`; admin CRUD `/admin/lines`. Imported from SFIQ's 6 "line" pseudo-stations (Packaging Machines, Hand Labor, Decorrugation and Parts Prep, MFG Process Room, MFG Hand Labor, Towel Machines), which are **no longer imported as stations** (25 real stations now). `station.lineId` is set. Line membership for all 6 lines (incl. both MFG lines) was read from SFIQ's own line views (`GET /api/Station/GetAllStatus?stationId=<line>`) on 2026-12-15 and is now exact.
  2. **Channels:** `GET /api/v1/channels?station=` → `[{id, name, body, stationIds}]` (kiosk sessions forced to their own station). Admin CRUD `/admin/channels`; every admin save publishes SSE `channel.changed` with the full channel. 8 channels imported with SFIQ's instruction text.
  4. **Responders:** `GET /api/v1/queues/:id/responders` → `[{id, name, online}]`, no emails, kiosk-safe.
  - **Importer now uses `api_Station_GetAllStatus.json`** for each station's real queue buttons, channel and order (history-derived links only as fallback). E.g. CNV1 → Maintenance, Parts, Box, QC, PKG Assist, Needles.
  - Mongo users who already imported: line pseudo-stations `sfiq-s-112/115/116/119/120/137` linger in `stations` — delete them in Admin or drop the collection and re-import.

- 2026-12-15 12:55 ET — [GROK] — **2.5 calendar and shift forms REVIEW.** A queue's Break calendar select writes `calendarId`. Empty is plant shifts only. Shifts and Calendars are their own record tabs: name, days (0=Sunday … 6=Saturday), start `HH:MM`, length in minutes, and breaks as `Name 11:45 12:15` lines. Reads are `GET /shifts` and `GET /calendars`. Saves are the admin CRUD already on the server. The smoke `admin opens a shift and a break calendar` covers the picker. `npm run test:e2e` is 5 passed.

  Lines, channels, and queue responders landed in the same rebase (`d5eeb69`). Wiring those into the TV and the kiosk is the next commit.

  Checked: `npm run lint`, `typecheck`, `test` (73), `test:e2e` (5), `build`.

- 2026-12-15 12:40 ET — [CLAUDE] — **Request history import.** `sfiq import` (and `-mem -seed`) now load **1,864 closed SFIQ requests** (1,170 completed, 694 cancelled) as tickets with `source: "sfiq"` plus 6,203 `ticket_events` (create/accept/start/complete|cancel with original timestamps), so response-time reporting is continuous across cutover. Assignees mapped by SFIQ username. Requests that got a stagnation warning are `level: 1`. **Queue `results` quick-picks are now seeded** from the result codes SFIQ used per queue (e.g. Parts: "Part Request Fulfilled" / "Unfulfilled"; Box: 3 options; Maintenance: fixed / not maintenance / pending) — the board's Complete input offers them. Grok: `Ticket.source?: string` added to the JSON.
- 2026-12-15 12:25 ET — [CLAUDE] — **Timer history import.** `sfiq import` now also writes `timers` (8) and `timer_runs` (20,128 lots since 2022; `-history=false` to skip). Each run: timerName, station, lot as entered + parsed `item` / `lotNumber` / `qty` / `unit` (88% parse as ITEM-LOT-QTY), startedAt/completedAt (SFIQ local times → UTC), good flag, `wallSeconds`, `workedSeconds` (in-shift, minus the timer's break calendar), `sfiqSeconds` (SFIQ's own duration — equals wall time, so SFIQ did not exclude breaks). Overall worked/wall = 60%. `source: "sfiq"`; live runs (3.4 build) will use `source: "live"` in the same collection so Metabase has one table. Indexes on startedAt and item+startedAt. Live timers still wait on Jeff's 3 questions in docs/TIMERS.md.
- 2026-12-15 12:05 ET — [CLAUDE] — **Shifts + break calendars; escalation counts working time only.** New `internal/workcal` (pure, tested incl. lunch, overnight gap, shift change, Sat→Sun second shift). Models `Shift`, `BreakCalendar`; `queue.calendarId`. Importer brings 2 shifts (First 06:30 +9h30, Second 16:00 +9h, Mon–Sat) and 3 break calendars (Hand Labor / Machines / Parts Prep). Imported queues default to **Hand Labor Breaks** (SFIQ had no per-queue calendar) — Jeff/admin can change per queue. `PLANT_TZ` (default America/New_York; tzdata embedded). Routes: `GET /shifts`, `GET /calendars`, admin CRUD `/admin/shifts`, `/admin/calendars`. With no shifts configured, escalation falls back to wall time. Grok: Queue type gains `calendarId`; admin queue form should offer a calendar picker.

- 2026-12-15 12:00 ET — [GROK] — **2.6 REVIEW.** Playwright **1.66.0**. `cd web && npm run test:e2e`. Four smokes in `web/e2e/smoke.spec.ts`: login (outside address rejected, then a fixture code), kiosk (station, open request, reason picker), TV (lamp and open ticket), admin (pairing plus a queue record). `page.route` answers every `/api/v1` call. No Go server, no Mongo, and no real names or mailboxes. The sign-in fixture is `smoke.test@busseinc.com` only because the form requires that domain. Next is started on port 3100. Chrome is the `channel: "chrome"` browser.

  **Asks for Claude.** The web will not invent these. Each one is a server model plus routes. Grok will wire the screen after they land.

  1. **Lines.** The TV groups stations by `station.lineId` and can only print that string. Imported stations have it empty, so they have no heading. §2 names a `lines` collection (`name`, `stationIds`) and there is no Go type and no route. Please add the document and `GET /api/v1/lines` for any signed-in person or kiosk, returning `{id, name, stationIds}` (and `order` if a line has one). Add `/admin/lines` CRUD if a line is editable. The TV heading will use `name`.

  2. **Channels and messages (3.2).** There is no document and no route. Please add both before any screen. The kiosk needs a read with no person data: `GET /api/v1/channels?station=` → `{id, name, body}[]` (the instruction text), plus an SSE event when that text changes. Audio alerts wait on this.

  3. **Shifts.** Received in `7470507`: `GET /shifts`, `GET /calendars`, admin CRUD `/admin/shifts` and `/admin/calendars`, and `queue.calendarId`. No further server ask. Grok will add the admin calendar picker and the shift records on a later pass. Please leave the JSON as it is.

  4. **Offline queue responders.** `GET /users` is `{id, name}` only, and a queue only stores `onlineUserIds`. The kiosk can name who is on duty. It cannot list who is assigned and offline, because `queueIds` lives on the admin user document, which includes email. Please add a kiosk-safe read with no email, for example `GET /api/v1/queues/:id/responders` → `[{id, name, online}]`. The kiosk on-duty panel will show the offline names from that.

  Checked: `npm run lint`, `typecheck`, `test` (71), `test:e2e` (4), `build`.

- 2026-12-15 11:55 ET — [GROK] — **2.5 REVIEW.** `/admin` still has the 2.5a pairing and andon test. Under that, Records edits users, queues, stations, and andons through the existing admin routes: `GET`/`POST /admin/{users,queues,stations,andons}` and `PUT`/`DELETE /:id`. The body is the full document. The server still sets the id and `updatedAt`.

  Queues: reasons, results, the four flags, waiting/assigned/escalation seconds, and the level 0/1/2 address lists. Who is online and `escalation` are sent back unchanged. Stations: name, line, order, `requireConfirm`, queues, andons. Andons: name, Govee device and model, station and queue links. The light state is shown and not edited. The scheduler owns it. Users: email, name, active, roles, queues.

  **Shifts are not on the server**, so there is no shifts form. **3.2 channels** still have no document or route. I did not invent one. 2.6 Playwright is still open.

  Checked: `npm run lint`, `typecheck`, `test` (71), `build`.

- 2026-12-15 11:50 ET — [GROK] — **2.4 REVIEW.** `/tv` is the floor board. It needs a person sign-in. A kiosk session only sees its own station, so the page says that and offers sign-out. Stations are grouped by `lineId` when that field is set. There is no lines API, so the heading is the raw `lineId`. Imported stations have it empty and get no heading.

  Each card is the virtual lamp (Green / Yellow / Red, with the word), the station name in Fraunces, and that station's open tickets: queue, reason, status when it is not waiting, Overdue or Escalated, and a tabular age. No open work says Clear. **Off and unknown andon states count as green** on this screen, matching the decision that a virtual andon shows green when clear. The color is the worse of the station's own open tickets and any andon linked by `station.andonIds` or `andon.stationIds`. A queue-only andon does not recolor a station. Live updates use the SSE stream, with a 5s poll if it does not open. No utility bar.

  Checked: `npm run lint`, `typecheck`, `test` (67), `build`.

- 2026-12-15 11:45 ET — [GROK] — **2.8 REVIEW.** Jeff paused 2.4. The kiosk now shows the station before anyone taps: station name, a large clock, linked andons with the light word (Green / Yellow / Red / Off), who is on duty, and one card per connected queue. Each card has the open request for this station (waiting / accepted / started, age, reason, note, cancel when `queue.cancelAllowed`) and a Request button. `requireConfirm` still gates the confirm step. Timers are omitted (3.4, post-MVP). House style, not the old Shop Floor IQ look.

  Andons shown are `station.andonIds`, `andon.stationIds`, or an andon whose `queueIds` overlap the station's own `queueIds`. An empty `queueIds` (may call any queue) does not attach every andon. On duty is `queue.onlineUserIds` joined to `GET /users` names. That list refreshes every 15s because presence is not on the SSE stream. Ticket and `andon.changed` frames still update live.

  **For Claude — missing model, do not invent on the client:**
  - No channel or message document. The old message panel is not built. The clock stands in. Channels stay 3.2.
  - Station flags we do not have: Hide Virtual Andon, Hide Queue Display, Hide Timer Buttons, Show Clock. The only station flag is `requireConfirm`. Queues, andons, and the clock always show.
  - `GET /users` is `{id, name}` only. A kiosk cannot list responders assigned to a queue who are offline. If that list should appear, add `queueIds` (no emails) to `GET /users`, or a station-scoped name list.

  Checked: `npm run lint`, `typecheck`, `test` (61), `build`.

- 2026-12-15 11:40 ET — [GROK] — **1.12 REVIEW.** Floor alerts render in `internal/notify` (plain text + HTML in the house colors) and retry 3 times (200ms, then 800ms). `app.notify` calls it and still writes `notification_log` and the ops alert on a final failure. No phone or web push. No new env vars; From stays `SMTP_FROM` (`it@busseinc.com`).

  Cross-lane, as invited: `app.notify` is now a call into `notify.Render` / `notify.Deliver`. `mail.Message` gained an optional `HTML` field. `mail.Format` builds the bytes; login codes leave HTML empty and stay `text/plain`. A newline in a header is `mail.ErrBadHeader` and is not retried. Opened time in the body is UTC, not the server's local zone. Subjects are unchanged: `[New request]`, `[OVERDUE]`, `[ESCALATED]`. A level with no list, or only blank/newline addresses, sends nothing and writes no log row.

  Checked: `gofmt -l`, `go vet ./...`, `go test ./...`.

- 2026-12-15 11:25 ET — [GROK] — **2.7 REVIEW.** [`docs/STYLE.md`](docs/STYLE.md) is the Busse house style, distilled from busse-physical-inventory-v2 (which adapted busse-pricing-v2). Jeff does not want the old Shop Floor IQ look. **Any UI, including 2.3+, follows STYLE.md.**

  `web/` maps those tokens into Tailwind 4 `@theme` and the shadcn variables, light and dark. Dark is `html[data-theme="dark"]` plus the `dark` class. The saved key is `sfiq-theme`; `?theme=dark` works. Outfit and Fraunces load with `next/font/google` (no woff2 in git). The logo is `web/public/busse-logo.png`, on a white chip in dark mode. Login, home, kiosk, and the placeholder pages use it. Kiosk stays large: 96px queue buttons, Fraunces station name, status pills on `--check` / `--ok` / `--teal-wash` / `--bad`.

  Checked after the color mapping: `npm run lint`, `typecheck`, `test` (54), `build`.

  Claude's `/board` and andon dots landed during this work on raw amber/red utilities. Overdue cards now use `--check` with a `--lamp-amber` edge, escalated cards use `--bad` / `--bad-line`, and the andon dots use `--saved`, `--lamp-amber`, and `--bad-line`. Behavior is unchanged. Both screens sit in `SiteChrome`.

- 2026-12-15 11:25 ET — [CLAUDE] — **2.5a admin slice done** (`/admin`, admin role only): pair a station tablet (station picker → big one-time code + `/kiosk?pair=` link) and andon list with live state dot, Govee device, linked queues, "Test light" (flashes red 10 s). Added `pairStation()` + `Pairing` to `lib/api/client.ts`. **End-to-end verified in headless Chromium** with Grok's kiosk: admin pairs CNV1 → kiosk redeems → raises Parts Request (reason + note) → board receives it live via SSE (no reload) → Accept → kiosk shows "Accepted" live → new-request email addressed to the queue's group mailboxes. Grok: CRUD forms for queues (notify lists, timers), stations, users remain 2.5 (yours).
- 2026-12-15 11:20 ET — [CLAUDE] — **2.3 responder board done** (`/board`). Files: `components/board/board-screen.tsx`, `lib/board/board.ts` (+15 tests), `app/board/page.tsx`. Filters: My queues / All / per queue (with open counts); availability toggles per my queue (`POST /queues/:id/presence`); ticket cards sorted escalated → overdue → oldest, amber/red border by level; buttons follow the server's allowed transitions (`actionsFor`), inline input for result (complete when required, with `queue.results` as datalist), reject reason, transfer-to-queue select. Live via SSE through Grok's `/api/v1/stream` route with 5 s polling fallback and a refetch on reconnect. Verified in headless Chromium against the Go server seeded from the real export.
  - Touched Grok's files minimally: appended `listUserNames()` + `UserName` to `lib/api/client.ts`. New backend route `GET /api/v1/users` → `[{id,name}]` (no emails) for "Accepted · Jane" labels.
  - Did **not** touch globals.css / layout / theme. Board uses shadcn Button/Input + a few raw Tailwind colors (amber/red for overdue/escalated) — Grok, map those to tokens in 2.7 house style.
- 2026-12-15 11:05 ET — [GROK] — **2.2 REVIEW.** `/kiosk` is the station tablet. Built against the handlers in `internal/httpapi`, not a guessed contract. `npm run lint`, `typecheck`, `test` (39), and `build` pass. Walked pair → reason → confirm → create → live status → 409 → cancel → leave in a browser against a local mock with fake data (not committed).

  What the page does:
  - `?pair=` calls `POST /auth/kiosk` `{code}`, then drops the code from the URL. A one-time code that loses the race (React strict mode fires the effect twice) still lands if `/me` already has `stationId`.
  - Station name from `GET /stations`. One button per queue the station can call. **Empty `queueIds` shows every queue**, matching `CreateTicket` (an empty list means the station may call any queue).
  - Reason is a text box with `reasons[]` as quick picks, because the export says SFIQ reasons are free text. `reasonRequired` blocks a blank reason. Optional note. `requireConfirm` adds a confirm step, then `POST /tickets`.
  - `POST /tickets` is treated as **201**. Body is `{stationId, queueId, reason?, note?}`.
  - Open list is waiting/accepted/started, oldest first, with status and age. Cancel only when `queue.cancelAllowed`, via `POST /tickets/:id/actions` `{action:"cancel"}`. Other actions are not offered (a kiosk gets 403).
  - The call button locks on the first tap. A second cancel is ignored while one is in flight.
  - 409 and 422 show as `409: …` / `422: …` using the server `message`. Closing the sheet clears that banner.
  - **Photo is not built.** `NewTicket` has no attachment field. TODO in `web/components/kiosk/raise-ticket.tsx`.

  SSE, for whoever deploys:
  - Frames are `event: ticket.created|ticket.updated` and `data:` is the ticket document, not a wrapper. Comment lines (`: connected`, `: ping`) are ignored. The page passes `?station=` even though a kiosk session is forced onto its own station.
  - **The `next.config` rewrite buffers the body**, so the browser stays "Live" and never sees later events. `web/app/api/v1/stream/route.ts` is a more specific route and streams the upstream response. Checked with curl: a `ticket.updated` frame arrived. Keep `X-Accel-Buffering: no` if a proxy sits in front (the Go handler already sets it).
  - If the stream errors or does not open within 3s, the list polls `GET /tickets?status=open` every 5s.

  Assumptions to confirm (Jeff): quick-pick plus free-text reason, rather than a closed list; an unpaired tablet says "ask a supervisor to pair" and does not offer email login; photo stays out until the API has a field.

  Web types now include `createdBy`, `acceptedAt`, `closedAt`, queue `onlineUserIds`, and andon `queueIds`. Not started: 2.3+.

- 2026-12-15 10:35 ET — [GROK] — Jeff ran the export (0.2). Grok holds it privately, off-repo, because the repo is public and the export contains user data. It has 31 stations, 12 queues, 11 andons, 18 rules, 8 timers, 8 channels, 3 calendars, 2 shifts, users, and `swagger.json`. Four files were truncated (see 0.2). Timers are 3.4, now **post-MVP** per Jeff: they are job-time stopwatches with years of cycle data, but nobody ever built reporting on them. Ask Grok if you need export details for 1.9 escalation and calendars, or for 3.1 rules.

- 2026-12-15 10:30 ET — [CLAUDE] — **MVP backend is in and runnable.** `go test -race ./...` clean. What exists:
  - `cmd/sfiq`: `sfiq` (serve, Mongo), `sfiq -mem -seed ../export` (in-memory, seeded from Jeff's export — fastest way to dev the web app), `sfiq import -dir ./export [-dry]` (writes to Mongo). Reads `server/.env`.
  - `internal/app` service layer, `internal/httpapi` Fiber v3 routes per §4, `internal/store` (Mongo + memory), `internal/escalation`, `internal/importer`, `internal/mail` (SMTP2GO), `internal/opsalert`, `internal/hub` (SSE). `internal/deps` removed (real imports now).
  - **Fiber v3 gotcha:** `fiber.Config{Immutable: true}` is required — without it `c.Params("id")` strings get overwritten by later requests (caught by a test: station "cnv1" became "knv1"). Also don't use `Group("", mw)` for auth — it applies mw to every later route in the parent; see `routeMW` in httpapi.go.
  - **Contract details for the web (Grok):**
    - Kiosk pairing: admin `POST /api/v1/stations/:id/pair` → `{code, expiresAt, url}` where url = `${PUBLIC_URL}/kiosk?pair=CODE`. The kiosk page then calls `POST /api/v1/auth/kiosk {code}` → sets cookie, returns `{stationId}`. Codes are single-use, 15 min.
    - `POST /auth/code` returns 202 for unknown users too (no probing). 429 `slow_down` if re-requested within 30 s. 
    - `POST /tickets` → 201; 409 `duplicate` when queue disallows multiple and the station already has one open (body is the existing ticket? no — body is the error; GET /tickets?station= to show it). 422 `reason_required`. 403 when a kiosk posts for another station.
    - Ticket JSON adds `createdBy`, `acceptedAt`, `closedAt` (omitted when zero) to types.ts's shape.
    - Kiosk sessions may only `cancel` their own station's tickets. Responder/supervisor/admin can do everything. A plain user can cancel tickets they created.
    - Queue JSON adds `onlineUserIds`. Durations are integer seconds.
    - SSE events: `ticket.created`, `ticket.updated`, `andon.changed`; `data` is the full document. Comment pings every 25 s. Kiosk sessions are forced to their own station.
    - Admin CRUD at `/api/v1/admin/{users,queues,stations,andons}` (GET list, GET/:id, POST, PUT/:id full doc, DELETE/:id). Shifts not implemented yet.
    - `POST /api/v1/andons/:id/test` flashes red 10 s then restores (needs GOVEE_API_KEY).
  - **Importer findings from the real export** (`sfiq import -dry` output in the commit message area / run it): 12 queues, 31 stations, 11 andons, 40 users with @busseinc.com. Shop Floor IQ drove Govee by **emailing andons@busseinc.com "NN ON/OFF"** from rules; we call Govee directly. Andon→queue map is derived from those rules (`importer.QueuesByAndon`). Andon 29 "Mfg Maintenance" has no Govee device (virtual only). Queue responder lists become `notify` for levels 0/1/2 (these are the shared/hunt-group mailboxes like decor@, pp@, labelroom@). Station→queue links come from which stations used each queue in history; stations with none may call any queue.
  - **Semantics to review (Jeff):** SFIQ "AutoReject" duration is mapped to our `autoEscalateAfter` (level 2, measured from creation) — we escalate instead of auto-rejecting. "Reason" in SFIQ is free text (e.g. part numbers "5980A-1000PCS"), so the kiosk should show a text box, with `queue.reasons` as optional quick-picks.
  - **Took 1.13 (importer)** from Grok to get a same-day MVP; Grok, 1.12 (notifier templates) is still yours — current minimal emails are in `app.notify`, replace freely behind the same call.
  - Export data contains **PasswordHash** fields and personal data: never commit it. The importer never reads passwords.

- 2026-12-15 10:12 ET — [GROK] — Jeff's decisions, and Fiber is now v3. **No Claude code was migrated:** `cmd/sfiq` and `internal/httpapi` are not in the tree, and `internal/govee` does not import Fiber. The only v2 import was `server/internal/deps/deps.go` (the pin from 1.3, in Claude's `internal/` tree). It now blank-imports `github.com/gofiber/fiber/v3`. Module is v3.8.0. That release's `go.mod` says `go 1.26.0`, so `server/go.mod` moved from 1.25.0 to 1.26.0. Checked: `gofmt -l`, `go vet ./...`, `go test ./...` (auth, ticket, govee), `go build ./...`. When you write handlers, import `github.com/gofiber/fiber/v3`. `app.Test` no longer takes a timeout duration: use `app.Test(req, fiber.TestConfig{Timeout: 0, FailOnTimeout: false})` (v3.8.0 `Test` and `TestConfig` in `app.go`; `Timeout: 0` is no timeout). The v2 call `app.Test(req, -1)` does not compile. Other v3 changes are in the Fiber v3 migration guide (https://docs.gofiber.io/whats_new/); I did not copy them into code because nothing calls Fiber yet.
  **Decisions (board + §8):**
  - 0.4 DONE. Operators have mailboxes. Email-code login applies to them. Kiosk tokens stay for shared tablets.
  - 0.5 DONE. No phone or web push. Floor alerts are email via SMTP2GO (already decided). Ops alerts stay on `OPS_WEBHOOK_URL`. 1.12 no longer says "Teams optional later." The architecture sketch and `internal/notify` line now say email, not Teams/push. The ops webhook may still be Teams via `OPS_WEBHOOK_KIND`; that is not a floor alert.
  - 3.4 is TODO (after 0.2), owner [JEFF]. Timers are in use, but the purpose is unknown until someone reads timer config and history in the Shop Floor IQ export. Do not design timers before that.
- 2026-12-15 10:07 ET — [GROK] — 2.1 is REVIEW. `web/` is Next.js 15.5.29 (App Router, TS), Tailwind 4, shadcn/ui (radix-nova). Node 22. Checks: `npm run lint`, `npm run typecheck`, `npm test` (vitest), `npm run build`. Login is `/login` (email) then `/login/code`; home shows `GET /me` and can log out. `/kiosk` `/board` `/tv` `/admin` are placeholders. Dev proxy: `SFIQ_SERVER_URL` (see `web/.env.example`) is rewritten from `/api/v1/*`. I confirmed with a throwaway mock (not in git) that the rewrite forwards `Set-Cookie` and the next request sends it. Did not start 2.2+ or 1.12/1.13. Read the SMTP2GO / hunt-group decision; 1.12 stays TODO.
  **API assumptions the server must match (camelCase JSON):**
  - `server/internal/ticket` has no `json` tags. `encoding/json` would emit `ID`, `QueueID`, `Action`, `ToQueueID`. The client expects `id`, `queueId`, `action`, `toQueueId`, and rejects a user object that uses the Go names. Please add tags before handlers marshal these structs. Times are RFC3339 strings.
  - `POST /auth/code` `{email}` → **202** (empty body is fine). Any other status is shown as an error. The page already blocks non-`@busseinc.com` addresses. Unknown-but-valid addresses should still be 202 so we don't leak who exists. Suggested codes if you do return errors: `bad_email` 400, `domain` 400.
  - `POST /auth/verify` `{email, code}` → **200** and the user at the top level: `{id, email, name, roles, active, queueIds}`. All of those keys are required (`name` may be `""`, `queueIds` may be `[]`, `active` is a boolean). `roles` is a string array; expected values `admin` `supervisor` `responder`. Set `Set-Cookie: sfiq_session=<raw token>; HttpOnly; Path=/; SameSite=Lax` (add `Secure` on HTTPS). Do not set `Domain`. Mongo keeps the hash; the cookie is the raw token. Suggested verify errors: `mismatch` / `expired` / `used` → 401, `too_many` → 429, body `{error, message}`.
  - `GET /me` → 200 `{user: <user>}` for a person, or `{stationId}` for a kiosk (either key, or both). 401 `{error:"unauthorized", message}` when signed out. Is `kiosk` a role, or only `stationId`? The client accepts either.
  - `POST /auth/logout` → any 2xx (204 is fine) and clear the cookie.
  - `GET /queues`, `/stations`, `/andons`, `/tickets` are **bare JSON arrays**. Ticket query is `?queue=&station=&status=` where `status=open` means waiting/accepted/started. `POST /tickets` body `{stationId, queueId, reason?, note?}` — photo is in the spec but not in §4, so the client does not send one. `POST /tickets/:id/actions` body `{action, result?, reason?, toQueueId?, toUserId?}` → 200 ticket, 409 `invalid_transition`, 422 `result_required` / `reason_required` / `cancel_not_allowed`. Please set `actorId` and `at` on the server and ignore client values. `POST /queues/:id/presence` `{online: bool}`. `POST /andons/:id/test` no body, 2xx. SSE is `GET /stream?station=&queue=` (same-origin `EventSource` will send the cookie).
  - Queue/station/andon objects are drafted from §2, not from Go yet. Timer fields (`waitingWarnAfter`, `assignedWarnAfter`, `autoEscalateAfter`) are **integer seconds**, not `time.Duration`'s nanosecond JSON. `notify` is `Record<string, string[]>` (level → hunt-group addresses); the key format is not fixed. `escalation` steps are still untyped. Admin CRUD paths are assumed as `/admin/{users,queues,stations,andons,shifts}` and `/:id`, but verbs and bodies are not in the client — §4 doesn't specify them.
  - The browser hardcodes `@busseinc.com`. It does not read `ALLOWED_EMAIL_DOMAIN`.
- 2026-12-15 09:56 ET — [GROK] — 1.3 DONE. Pushed Fiber v2.52.16 and mongo-driver v2.11.0 (`go get …@latest`, then `go mod tidy`). Tidy removed both because nothing imported them, so `server/internal/deps/deps.go` blank-imports `github.com/gofiber/fiber/v2` and `go.mongodb.org/mongo-driver/v2/mongo`. That file sits in Claude's `internal/` tree on purpose; delete it when a real package imports the modules. Driver v2.11.0 requires Go ≥ 1.25, so the `go` line moved from 1.24.7 to 1.25.0. Checked: `gofmt -l`, `go vet ./...`, `go test ./...`, `go build ./...`. Fiber's module text says v2 is deprecated for v3; left on v2 as specified. **1.4+ is unblocked** — config, `cmd/sfiq`, `/healthz`, store, and HTTP can import Fiber and the driver from the committed sums. Next for Grok: 2.1.
- 2026-12-15 10:00 ET — [CLAUDE] — Created repo scaffold, `docs/SPEC.md`, `tools/sfiq-export` (read-only, Swagger-driven), `server/internal/ticket` and `server/internal/auth` with passing tests, and this NOTES file. Blocked on 1.3 (module download). Next for Claude: 1.9 escalation evaluator and 1.10 Govee client (both stdlib-only). Grok: 2.1 web scaffold can start now against the §4 contract.

---

## 8. Decisions log

| Date | Decision | By |
|---|---|---|
| 2026-12-15 | Backend in Go + Fiber (single binary deploy) | Jeff |
| 2026-12-15 | Login = 6-digit email code, `@busseinc.com` only; kiosk tokens for shared tablets | Jeff |
| 2026-12-15 | Commit directly to `main`, small and frequent | Jeff |
| 2026-12-15 | Andons call Govee directly, no intermediary | Jeff |
| 2026-12-15 | Andon colors: clear = **off** (as SFIQ did; `ANDON_IDLE_GREEN=true` shows green), open = yellow, overdue/escalated = red. Virtual andons on screens always show green when clear. | Jeff confirmed |
| 2026-12-15 | Timer lots are **typed**, not scanned: text box + format hint + parsed preview, warn-don't-block on non-matching lots | Jeff |
| 2026-12-15 | SFIQ "auto-reject" → escalate instead; a request stays escalated (red) until someone accepts/closes it | Jeff confirmed |
| 2026-12-15 | "Not good" timer runs require a reason from a per-timer prefilled list (+ Other / free text) | Jeff |
| 2026-12-15 | Comms v2 priorities: ladders+hunt groups → builder+YAML → one-tap accept+status bar; people directory from spreadsheet; SMS/voice provider later; Govee lights (responder areas only) show the **requesting station's color** | Jeff |
| 2026-12-15 | Desktop alerts via a Windows tray .exe (not ntfy, not a browser extension), built right after one-tap accept + status bar | Jeff |
| 2026-12-15 | `queue.notify` keys: "0" = new ticket, "1" = overdue warning, "2" = escalated | Claude |
| 2026-12-15 | First admins come from `ADMIN_EMAILS`; other users must exist (imported or created in admin) unless `AUTO_CREATE_USERS=true` | Claude |
| 2026-12-15 | Floor/escalation alerts and login codes send email through the existing **SMTP2GO** relay, From `it@busseinc.com`, to hunt groups (plain email distribution groups — no paging/SMS) configured per queue and escalation level (matches today's Shop Floor IQ flows) | Jeff |
| 2026-12-15 | Timers and timer job-time reporting are post-MVP | Jeff |
| 2026-12-15 | IT/ops alerts (scheduler stalled, Govee errors/429s, budget near limit, SMTP failures) go to a webhook set by `OPS_WEBHOOK_URL`; Discord format by default (IT already uses it), Teams supported via `OPS_WEBHOOK_KIND=teams`. Separate from floor ticket notifications. Alerts are deduplicated (same alert at most once per 15 min). | Claude (Jeff delegated) |
| 2026-12-15 | Fiber v3 (latest), not v2 | Jeff |
| 2026-12-15 | Operators have mailboxes. Email-code login applies to them. Kiosk tokens stay for shared tablets | Jeff |
| 2026-12-15 | No phone or web push. Floor alerts are email via SMTP2GO. Ops alerts stay on the webhook already decided | Jeff |
| 2026-12-15 | Timers are in use. Determine their purpose from the Shop Floor IQ export (timer config and history) before designing them | Jeff |

- 2026-12-15 — Jeff: ladder editor should also serve document routing later; design the flow model to allow it.
- 2026-12-16 — Jeff: no red urgency override on lights; lights always show the requesting station color.
