# Feature spec

Living copy: the Claude doc "Shop Floor IQ replacement — feature spec". This file is the repo's working copy.

## Current Shop Floor IQ footprint (Busse, Dec 2026)

31 stations · 12 queues · 11 andons (Govee) · 8 channels · 18 rules · 8 timers · 2 shifts · 3 calendars · 42 users · 0 display drivers.

Queues: Printer Problem, Maintenance Request, Warehouse Parts Request, DHR Request,
Rush (Q3) Parts Request, Parts Request, Box Request, Quality Control (QC) Request,
PKG Department Assistance Request, Needles Parts Request, MFG Maintenance Request,
TOWEL Maintenance Request.

## 1. Login and identity (MVP)
- Email passcode: 6-digit code to an `@busseinc.com` address; 10 min expiry, single use, send + attempt rate limits.
- Domain lock; admin can enable/disable users; unknown busseinc.com addresses either auto-create as pending or are refused (setting).
- Delivery via Microsoft 365 (SMTP relay or Graph sendMail).
- Long-lived sessions (httpOnly cookie); admin can revoke.
- Station kiosk mode: admin pairs a tablet to a station once (long-lived device token). Kiosk can raise tickets for its station and view its station only.
- Roles: admin, supervisor, responder, kiosk.

## 2. Raising tickets (MVP)
- One-tap buttons per station for each queue the station may call.
- Reason list per queue, `reasonRequired` flag. Optional note + photo.
- Per-queue `multipleAllowed`, `cancelAllowed`.
- Live status on station screen. Optional confirm-before-submit per station.

## 3. Responding (MVP)
- Lifecycle: `waiting → accepted → started → completed`; side paths `rejected`, `cancelled`, `transferred`.
- Responder board per queue, sorted by age, colored by escalation level.
- Accept / Start / Complete / Reject(reason) / Transfer(queue or user) / Pick up.
- Result codes on completion, `resultRequired` per queue.
- Responder online/offline per queue.

## 4. Escalation (MVP)
- Per queue: `waitingWarnAfter`, `assignedWarnAfter`, `autoEscalateAfter`, `depthThreshold`.
- Escalation ladder levels (responders → supervisor → manager + andon blink).
- Channels: on-screen + sound, web push, Teams webhook, email fallback.
- Pause clocks during breaks / outside shifts.
- Scheduler tick every ~15 s.

## 5. Andons — Govee (MVP)
- Direct Govee Developer API (`Govee-API-Key`). Limits: 10k req/day/account, 10/min/device — send on change only, coalesce, never poll in a loop.
- LAN API fallback where the model supports it (not subject to cloud limits) — verify models.
- State → color map (red open, yellow overdue, green clear, blink escalated).
- Virtual andon on screens; manual control + test in admin; history log.

## 6. Stations, lines, screens (MVP)
- Station config, line grouping with rollup, TV floor board, live updates (SSE/WebSocket).

## 7. Rules engine (Phase 2) — reproduce the 18 existing rules first.
## 8. Channels, messages, audio (Phase 2)
## 9. Timers (Phase 2 — confirm usage)
## 10. Reporting — every ticket event stored; Metabase dashboards on response/resolve times, reasons, escalations.
## 11. Admin/ops — config screens, audit log, SFIQ import, Proxmox VM, nightly Mongo backup, health alerts.

## Open questions
- Do operators have mailboxes, or shared tablets only?
- Govee models installed / LAN API support?
- Are the 8 timers used?
- Teams vs phone push for notifications?
- Which tickets need a named person for traceability (QC, DHR)?
