# Comms flows — design proposal (v2 of requests/queues)

> "The most important part of this app is the useful comms." — Jeff, 2026-12-15
>
> **Decisions (Jeff, 2026-12-15):** build ladders + hunt groups, then flow builder + YAML, then one-tap accept + status bar. People directory comes from a **spreadsheet upload**. SMS/voice provider decided later (browser push/email first). Govee lights only exist at responder areas, so a light shows the **color of the station** that needs them.
>
> Status: **PROPOSAL** — nothing here is built yet beyond what exists today (queues, notify lists per level, escalation levels 0/1/2, andons, shifts). Decisions needed are marked **DECIDE**.

## 1. What Shop Floor IQ did, and what we have today

SFIQ let an admin build a "comm" (e.g. *Ran out of erasers*): pick stations, default message, who's contacted, a hunt group that **widens** over time (worker → another worker → dept manager → area manager → director), stays open on everyone reached until closed, flips an andon.

Today in our app: a **queue** = one comm. It has fixed levels 0/1/2 with email lists, three timers, one andon mapping. It works, but: only 3 rungs, email only, no people hierarchy, no "who's busy", no color coding, no text definition.

## 2. Core idea: a Comm Flow

One document per comm. Everything the flow needs is in it, so it can be **built in the UI or written as text** (and the two are the same thing).

```yaml
# flows/ran-out-of-erasers.yaml
id: erasers
name: Ran out of erasers
icon: package               # station button icon
color: "#2F80ED"            # andon + UI color for this comm
stations: [line:Hand Labor, CNV1, Table]     # stations or whole lines
message: "{station} is out of erasers. {note}"
reasons: ["Erasers", "Erasers + pencils"]    # quick-picks; free text allowed
require: { reason: false, result: true }
results: ["Delivered", "Backordered"]
close_on: complete           # complete | accept  (stop escalating when…)
hours: plant                 # plant shifts/breaks pause the clock | always
ladder:
  - at: 0m
    notify: [group:Warehouse]              # hunt group: first available member
    channels: [screen, email, push]
    andon: { lights: [RECEIVING], color: comm, mode: solid }
  - at: 30m
    notify: [group:Warehouse/all]          # widen: every member
    channels: [email, sms]
  - at: 60m
    notify: [manager-of:Warehouse]         # role, resolved from the people directory
    channels: [email, sms]
    andon: { mode: blink }
  - at: 90m
    notify: [area-manager-of:Warehouse]
    channels: [email, sms, call]
  - at: 120m
    notify: [role:Director of Operations]
    channels: [email, sms, call]
repeat: 30m                  # after the last rung, re-ping everyone reached
skip_busy: true              # "jump the rung": if rung people are all on other open tickets, go to next rung now
```

Rungs are **cumulative**: once someone is reached they stay on the ticket (get updates, see it on their board) until it closes — exactly SFIQ's "remain open on all channels up the ring".

## 3. Building blocks

| Block | What | Notes |
|---|---|---|
| **People directory** | user + department + manager + phone + preferred channels + working hours (shift) | Hierarchy makes `manager-of:` / `area-manager-of:` work without listing names in every flow. **DECIDE:** source — type it in Admin, or import from AD/Entra (we have M365). |
| **Hunt groups** | ordered members, strategy `first-available` \| `all` \| `round-robin`, optional default contact | "Available" = on shift + marked online + not busy (configurable). Group mailboxes (decor@, pp@…) become a group with one member, so nothing breaks. |
| **Channels** | `screen` (board/kiosk/TV), `email` (SMTP2GO, now), `push` (phone browser notifications — free), `sms`, `call` (voice), `teams` (optional) | Each send is logged; outbox retries all of them. |
| **Andon actions** | per rung: which lights, color (`comm` color, `station` color, or explicit), solid/blink | See §6. |
| **Flow engine** | pure Go: given flow + ticket history + people + now → actions due | Same tested style as `escalation`; replaces fixed levels 0/1/2. Existing queues convert automatically (level 0/1/2 → rungs 0/warn/escalate). |

## 4. Acknowledge from anywhere (biggest usability win)

Every alert carries a **one-tap link** (signed, single ticket, expires when closed): *Accept* / *On my way* / *Can't — pass it on*. Works from email, SMS, push, no sign-in needed for that one action. Voice calls: "Press 1 to accept, 2 to pass." SMS: reply `1` to accept. Accepting **stops the ladder** (or not, per `close_on`) and tells the station "Jane is on the way".

## 5. Who's working what (status bar)

A live strip on the board, kiosk and TV:

> 🔧 **Mike R.** → CNV1 · Maintenance (12 min) · 📦 **Ana** → Dixie Vac 2 · Parts (3 min) · 🕒 **Waiting:** Pad Print 1 · QC (8 min, rung 2)

- Click a person → their open tickets. Station screens show "Mike is on his way" for their own requests.
- **Jump the rung:** if everyone on the current rung is already busy on another open ticket, the engine skips ahead (and says why in the ticket history), instead of waiting 30 min for someone who can't come.
- Responders can mark **Busy / Available / Off** from their phone.

## 6. Govee color coding

- **Comm color** (e.g. Maintenance orange, Parts blue, QC purple) **or station color** (each station gets a color; the light at the responder's area shows *which station* needs help). **DECIDE** which one drives the light; I'd suggest station color for responder-side lights, comm color for station-side lights.
- **Multiple open requests on one light:**
  - Lights with segments (RGBIC): Govee's API has per-segment color (`segmentedColorRgb`), so a lamp could show 2–3 stations at once as bands. Support varies by model and isn't guaranteed even when listed — must test on our H6052/H6076/H6008 before promising it.
  - Otherwise: show the **most urgent** (highest rung, then oldest), with blink for escalated.
  - Cycling colors is **not** feasible over the cloud API (10 calls/min/device and 10k/day for the whole account) — only possible with LAN control (task 3.5).

## 7. SMS and phone calls

| Option | Cost (approx, verify) | Setup | Notes |
|---|---|---|---|
| **Twilio** SMS + Voice | US SMS ~$0.008/segment + carrier fees; number ~$1.15/mo; voice per-minute | US **A2P 10DLC registration** required (brand + campaign, small one-time + monthly fees), or a verified toll-free number | Most docs/examples; voice "press 1 to accept" via TwiML |
| **Telnyx** | lower per-message (~$0.004 out, inbound free per their pricing) | same 10DLC/toll-free rules | cheaper at volume; fewer examples |
| **Web push** (phones via browser) | free | none | best first step: instant, no carrier rules; needs HTTPS on the server |
| **Teams** | included in M365 | incoming webhook per channel or Graph | good for managers/director rungs |

Volume estimate: ~1,900 requests/yr in SFIQ history → even with SMS on every rung, tens of dollars/yr. The real cost is the 10DLC paperwork (~1–3 weeks approval). **DECIDE** provider.

Phone calls (voice + TTS + keypress) are straightforward with Twilio/Telnyx once a number exists; good for the manager/director rungs only, to avoid noise.

## 8. Flows as text

- `flows/*.yaml` in a **separate config repo or the DB** — import/export from Admin; the UI builder edits the same JSON. Validation with clear errors ("rung 3 references group Warehose — did you mean Warehouse?").
- **Dry run / simulator:** pick a flow + station, see the timeline ("0m email Warehouse (Ana, Tom) → 30m SMS all… → 120m call Director") without sending anything. Great for Muhamad to sanity-check changes.
- Every change is versioned in the audit log; tickets remember which flow version they started on.

## 9. Visual builder (Admin → Comms)

Left: list of comms. Right: a vertical **ladder editor** — each rung a card (time, who, channels, andon) with drag to reorder, "+ add rung", live preview of the timeline and of the station button. Station picker grouped by line. "Test fire" sends to *you only*.

## 10. Suggested order

1. **Flow engine + ladder model** (convert existing 12 queues; no behavior change) — foundation.
2. **People directory + hunt groups** (dept, manager, hours) + `skip_busy`.
3. **Who's-working status bar** + one-tap accept links in emails.
4. **Ladder editor UI** + YAML import/export + dry-run simulator.
5. **Web push** to phones.
6. **SMS + voice** (after provider + 10DLC registration).
7. **Govee color coding** (comm/station colors; segments after testing the lamps).
