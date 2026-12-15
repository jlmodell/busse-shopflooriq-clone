# Running through an internet outage

Goal (Jeff, 2026-12-15): the floor keeps working if the internet is down. Everything core runs on the on-prem VM (`compose.yml`): MongoDB, API, web, escalation scheduler.

| Piece | Needs internet? | During an outage | Status |
|---|---|---|---|
| Station PCs, board, TV, admin | No (LAN → VM) | Works | ✅ |
| Tickets, escalation, timers, reporting data | No (local MongoDB) | Works | ✅ |
| Fonts / page assets | Only at **build** time | Works (self-hosted after build) | ✅ |
| Already-signed-in people (30-day sessions) and paired station PCs (1 year) | No | Works | ✅ |
| **New sign-ins** (6-digit code by email via SMTP2GO) | **Yes** | Break-glass: admin issues a code in Admin, or IT reads it from the server log | ✅ |
| **Alert emails** to hunt groups (SMTP2GO) | **Yes** | Queued in the outbox; all sent when the internet returns, marked "[Delayed]" | ✅ |
| **Govee lights** (cloud API) | **Yes** | Lights freeze; screens show the virtual andon; lights catch up automatically when back online | ⚠️ LAN control (3.5) pending Jeff's check |
| IT alerts (Discord webhook) | Yes | Not delivered | acceptable — logged on the VM |

## Plan
1. **3.5 Govee LAN control** — Govee lights accept commands on the local network (UDP) when "LAN Control" is on in the Govee app for each light. The server will use LAN first and cloud as fallback. Must confirm the H6052 / H6076 / H6008 support it.
2. **3.9 Email outbox** — failed sends are queued in MongoDB and retried when the internet returns (with a max age so stale "OVERDUE" emails aren't sent hours later).
3. **Sign-in during an outage** — options: (a) keep sessions long (already 30 days) so most people never notice; (b) an on-prem SMTP relay (M365 also needs internet, so no); (c) admin "break-glass" code shown on the VM console/log. Recommend (a) + (c).
