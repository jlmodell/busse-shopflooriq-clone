# Timers — what Shop Floor IQ does today (from the 2026-12-15 export) and proposed design

## What they are
They are **per-lot job stopwatches**, not countdowns. An operator starts a timer for a lot, it runs (pausing for breaks and off-shift time), and it is completed with a good/bad flag. All are `IsCountdown=false`, `AllowFloorStop=true`, `AutoStart=true`.

The "serial number" is an **item–lot–quantity** string typed or scanned by the operator, e.g. `9589R1-2330614-20CS`, `829-2310256-2700pcs`.

| Timer | Cycles | Last used | Last 30 days | Stations | Median duration | Break calendar |
|---|---|---|---|---|---|---|
| Hand Labor Stopwatch | 3,783 | today | 152 | CNV1 (3,559), CNV2, Table | 73 min | Hand Labor Breaks |
| Parts Prep Stopwatch | 4,238 | today | 126 | Parts Prep | 79 min | — |
| Decorrugation Stopwatch 1 | 6,191 | today | 94 | Decorrugation, Parts Prep | 103 min | — |
| Machines Stopwatch | 3,524 | today | 73 | Dixie Vac 1/2/3, Multivac, Koch | 15 h | Machines Breaks |
| Decorrugation Stopwatch 2 | 2,104 | today | 55 | Decorrugation | 3.3 h | — |
| Decorrugation Stopwatch 3 | 202 | Dec 2 | 1 | Decorrugation | days | — |
| Decorrugation Stopwatch 4 | 55 | Aug 2026 | 0 | Decorrugation | days | — |
| Machine Timer | 31 | Feb 2022 | 0 | Dixie Vac 2 | — | — (retire) |

~500 timed lots a month. Good/bad flag: ~4% marked not good overall (higher on Decorrugation 3).

Shifts: First 06:30–15:30, Second 16:00–01:00 (Mon–Sat). Break calendars include a 01:00–06:30 "Pre-Shift" block plus morning/lunch breaks.

## Why it matters
This is **labor time per lot** — the data needed for standard-vs-actual labor costing by item. Worth wiring to Metabase.

## Proposed design (Phase 2 — needs Jeff's OK)
- `timers` (config): name, stationIds, calendarId, allowFloorStop.
- `timer_runs`: timerId, stationId, lot (the serial string, parsed into item / lot / qty when it matches `ITEM-LOT-QTY`), startedAt, stoppedAt, completedAt, `segments[]` of {start, end}, good (bool), startedBy/completedBy, workedSeconds (excludes breaks/off-shift via calendar), wallSeconds.
- Kiosk: "Start job" (scan/type lot) → live elapsed (paused during breaks) → Pause/Resume → "Complete: Good / Not good". Several runs can be open per station (Decorrugation runs 4 at once).
- Importer: bring over config and history (~20k cycles) so reports have continuity.
- Retire "Machine Timer" (unused since 2022).

Open questions for Jeff:
1. ~~Scan or type?~~ **Answered 2026-12-15: they type it.** → Kiosk shows a large text box with the format hint `ITEM-LOT-QTY` (e.g. `9589R1-2330614-20CS`), upper-cases it, previews the parsed item / lot / qty, and **warns but does not block** when it doesn't match (12% of history doesn't).
2. ~~Reason on not good?~~ **Answered 2026-12-15: mark it and ask for a reason, with prefilled options** (editable per timer in Admin; "Other" allows free text). Starting list: Damaged packaging · Seal failure · Label wrong or missing · Missing components · Contamination / foreign material · Out of spec (dimensions) · Machine malfunction · Other.
3. Worked vs wall time: **both are stored on every run** (`workedSeconds`, `wallSeconds`), so this only decides which the screens show. Default: worked time, wall time on hover — change if Jeff prefers.
