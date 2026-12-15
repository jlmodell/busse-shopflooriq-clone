"use client";

import { useState } from "react";
import { RecordHistory } from "@/components/admin/record-history";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { adminDelete, adminSave, errorMessage } from "@/lib/api/client";
import {
  clock,
  dayNumbers,
  formatBreaks,
  lineOptions,
  lines,
  parseBreaks,
  seconds,
  toggleId,
  unlines,
} from "@/lib/admin/forms";
import type {
  Andon,
  BreakCalendar,
  Channel,
  Line,
  Queue,
  Shift,
  Station,
  User,
} from "@/lib/api/types";

type Kind =
  | "users"
  | "queues"
  | "stations"
  | "andons"
  | "lines"
  | "channels"
  | "shifts"
  | "calendars";

const WEEK = [
  { id: "0", name: "Sunday" },
  { id: "1", name: "Monday" },
  { id: "2", name: "Tuesday" },
  { id: "3", name: "Wednesday" },
  { id: "4", name: "Thursday" },
  { id: "5", name: "Friday" },
  { id: "6", name: "Saturday" },
];

type UserDraft = {
  kind: "users";
  id: string;
  email: string;
  name: string;
  active: boolean;
  roles: string[];
  queueIds: string[];
  createdAt: string;
  sfiqId: string;
};

type QueueDraft = {
  kind: "queues";
  id: string;
  name: string;
  reasons: string;
  results: string;
  reasonRequired: boolean;
  resultRequired: boolean;
  multipleAllowed: boolean;
  cancelAllowed: boolean;
  waitingWarnAfter: string;
  assignedWarnAfter: string;
  autoEscalateAfter: string;
  depthThreshold: string;
  notify0: string;
  notify1: string;
  notify2: string;
  onlineUserIds: string[];
  escalation: unknown[];
  calendarId: string;
  createdAt: string;
  sfiqId: string;
};

type LineDraft = {
  kind: "lines";
  id: string;
  name: string;
  order: string;
  stationIds: string[];
  createdAt: string;
  sfiqId: string;
};

type ChannelDraft = {
  kind: "channels";
  id: string;
  name: string;
  body: string;
  stationIds: string[];
  createdAt: string;
  sfiqId: string;
};

type ShiftDraft = {
  kind: "shifts";
  id: string;
  name: string;
  days: string[];
  start: string;
  minutes: string;
  createdAt: string;
  sfiqId: string;
};

type CalendarDraft = {
  kind: "calendars";
  id: string;
  name: string;
  days: string[];
  breaks: string;
  createdAt: string;
  sfiqId: string;
};

type StationDraft = {
  kind: "stations";
  id: string;
  name: string;
  lineId: string;
  order: string;
  requireConfirm: boolean;
  queueIds: string[];
  andonIds: string[];
  createdAt: string;
  sfiqId: string;
};

type AndonDraft = {
  kind: "andons";
  id: string;
  name: string;
  goveeDevice: string;
  goveeModel: string;
  stationIds: string[];
  queueIds: string[];
  state: string;
  lastSentAt: string;
  createdAt: string;
  sfiqId: string;
};

type Draft =
  | UserDraft
  | QueueDraft
  | StationDraft
  | AndonDraft
  | LineDraft
  | ChannelDraft
  | ShiftDraft
  | CalendarDraft;

const ROLES = ["admin", "supervisor", "responder"] as const;

function blank(kind: Kind): Draft {
  if (kind === "users") {
    return {
      kind,
      id: "",
      email: "",
      name: "",
      active: true,
      roles: ["responder"],
      queueIds: [],
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "queues") {
    return {
      kind,
      id: "",
      name: "",
      reasons: "",
      results: "",
      reasonRequired: false,
      resultRequired: false,
      multipleAllowed: true,
      cancelAllowed: true,
      waitingWarnAfter: "0",
      assignedWarnAfter: "0",
      autoEscalateAfter: "0",
      depthThreshold: "0",
      notify0: "",
      notify1: "",
      notify2: "",
      onlineUserIds: [],
      escalation: [],
      calendarId: "",
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "lines") {
    return {
      kind,
      id: "",
      name: "",
      order: "0",
      stationIds: [],
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "channels") {
    return {
      kind,
      id: "",
      name: "",
      body: "",
      stationIds: [],
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "shifts") {
    return {
      kind,
      id: "",
      name: "",
      days: ["1", "2", "3", "4", "5"],
      start: "06:30",
      minutes: "480",
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "calendars") {
    return {
      kind,
      id: "",
      name: "",
      days: ["1", "2", "3", "4", "5"],
      breaks: "",
      createdAt: "",
      sfiqId: "",
    };
  }
  if (kind === "stations") {
    return {
      kind,
      id: "",
      name: "",
      lineId: "",
      order: "0",
      requireConfirm: false,
      queueIds: [],
      andonIds: [],
      createdAt: "",
      sfiqId: "",
    };
  }
  return {
    kind,
    id: "",
    name: "",
    goveeDevice: "",
    goveeModel: "",
    stationIds: [],
    queueIds: [],
    state: "green",
    lastSentAt: "",
    createdAt: "",
    sfiqId: "",
  };
}

function fromUser(user: User): UserDraft {
  return {
    kind: "users",
    id: user.id,
    email: user.email,
    name: user.name,
    active: user.active,
    roles: user.roles,
    queueIds: user.queueIds ?? [],
    createdAt: user.createdAt ?? "",
    sfiqId: user.sfiqId ?? "",
  };
}

function fromQueue(queue: Queue): QueueDraft {
  return {
    kind: "queues",
    id: queue.id,
    name: queue.name,
    reasons: unlines(queue.reasons),
    results: unlines(queue.results),
    reasonRequired: queue.reasonRequired,
    resultRequired: queue.resultRequired,
    multipleAllowed: queue.multipleAllowed,
    cancelAllowed: queue.cancelAllowed,
    waitingWarnAfter: String(queue.waitingWarnAfter),
    assignedWarnAfter: String(queue.assignedWarnAfter),
    autoEscalateAfter: String(queue.autoEscalateAfter),
    depthThreshold: String(queue.depthThreshold),
    notify0: unlines(queue.notify?.["0"]),
    notify1: unlines(queue.notify?.["1"]),
    notify2: unlines(queue.notify?.["2"]),
    onlineUserIds: queue.onlineUserIds ?? [],
    escalation: queue.escalation ?? [],
    calendarId: queue.calendarId ?? "",
    createdAt: queue.createdAt,
    sfiqId: queue.sfiqId ?? "",
  };
}

function fromStation(station: Station): StationDraft {
  return {
    kind: "stations",
    id: station.id,
    name: station.name,
    lineId: station.lineId,
    order: String(station.order),
    requireConfirm: station.requireConfirm,
    queueIds: station.queueIds ?? [],
    andonIds: station.andonIds ?? [],
    createdAt: station.createdAt,
    sfiqId: station.sfiqId ?? "",
  };
}

function fromAndon(andon: Andon): AndonDraft {
  return {
    kind: "andons",
    id: andon.id,
    name: andon.name,
    goveeDevice: andon.goveeDevice,
    goveeModel: andon.goveeModel,
    stationIds: andon.stationIds ?? [],
    queueIds: andon.queueIds ?? [],
    state: andon.state || "green",
    lastSentAt: andon.lastSentAt ?? "",
    createdAt: andon.createdAt,
    sfiqId: andon.sfiqId ?? "",
  };
}

function fromLine(line: Line): LineDraft {
  return {
    kind: "lines",
    id: line.id,
    name: line.name,
    order: String(line.order),
    stationIds: line.stationIds ?? [],
    createdAt: line.createdAt ?? "",
    sfiqId: line.sfiqId ?? "",
  };
}

function fromChannel(channel: Channel): ChannelDraft {
  return {
    kind: "channels",
    id: channel.id,
    name: channel.name,
    body: channel.body,
    stationIds: channel.stationIds ?? [],
    createdAt: channel.createdAt ?? "",
    sfiqId: channel.sfiqId ?? "",
  };
}

function fromShift(shift: Shift): ShiftDraft {
  return {
    kind: "shifts",
    id: shift.id,
    name: shift.name,
    days: (shift.days ?? []).map(String),
    start: shift.start,
    minutes: String(shift.minutes),
    createdAt: shift.createdAt ?? "",
    sfiqId: shift.sfiqId ?? "",
  };
}

function fromCalendar(calendar: BreakCalendar): CalendarDraft {
  return {
    kind: "calendars",
    id: calendar.id,
    name: calendar.name,
    days: (calendar.days ?? []).map(String),
    breaks: formatBreaks(calendar.breaks),
    createdAt: calendar.createdAt ?? "",
    sfiqId: calendar.sfiqId ?? "",
  };
}

function bodyOf(draft: Draft): unknown {
  const sfiqId = draft.sfiqId || undefined;
  const createdAt = draft.createdAt || undefined;
  if (draft.kind === "users") {
    return {
      id: draft.id,
      email: draft.email.trim().toLowerCase(),
      name: draft.name.trim(),
      roles: draft.roles,
      active: draft.active,
      queueIds: draft.queueIds,
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "queues") {
    return {
      id: draft.id,
      name: draft.name.trim(),
      reasons: lines(draft.reasons),
      results: lines(draft.results),
      reasonRequired: draft.reasonRequired,
      resultRequired: draft.resultRequired,
      multipleAllowed: draft.multipleAllowed,
      cancelAllowed: draft.cancelAllowed,
      waitingWarnAfter: seconds(draft.waitingWarnAfter),
      assignedWarnAfter: seconds(draft.assignedWarnAfter),
      autoEscalateAfter: seconds(draft.autoEscalateAfter),
      depthThreshold: seconds(draft.depthThreshold),
      notify: {
        "0": lines(draft.notify0),
        "1": lines(draft.notify1),
        "2": lines(draft.notify2),
      },
      escalation: draft.escalation,
      onlineUserIds: draft.onlineUserIds,
      calendarId: draft.calendarId,
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "lines") {
    return {
      id: draft.id,
      name: draft.name.trim(),
      order: seconds(draft.order),
      stationIds: draft.stationIds,
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "channels") {
    return {
      id: draft.id,
      name: draft.name.trim(),
      body: draft.body.trim(),
      stationIds: draft.stationIds,
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "shifts") {
    return {
      id: draft.id,
      name: draft.name.trim(),
      days: dayNumbers(draft.days),
      start: draft.start.trim(),
      minutes: seconds(draft.minutes),
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "calendars") {
    const parsed = parseBreaks(draft.breaks);
    return {
      id: draft.id,
      name: draft.name.trim(),
      days: dayNumbers(draft.days),
      breaks: parsed.ok ? parsed.breaks : [],
      sfiqId,
      createdAt,
    };
  }
  if (draft.kind === "stations") {
    return {
      id: draft.id,
      name: draft.name.trim(),
      lineId: draft.lineId.trim(),
      order: seconds(draft.order),
      requireConfirm: draft.requireConfirm,
      queueIds: draft.queueIds,
      andonIds: draft.andonIds,
      sfiqId,
      createdAt,
    };
  }
  return {
    id: draft.id,
    name: draft.name.trim(),
    goveeDevice: draft.goveeDevice.trim(),
    goveeModel: draft.goveeModel.trim(),
    stationIds: draft.stationIds,
    queueIds: draft.queueIds,
    state: draft.state || "green",
    lastSentAt: draft.lastSentAt || undefined,
    sfiqId,
    createdAt,
  };
}

function problem(draft: Draft): string | null {
  if (draft.kind === "users" && !draft.email.trim().includes("@")) {
    return "Email is required.";
  }
  if (draft.kind !== "users" && draft.name.trim() === "") {
    return "Name is required.";
  }
  if (draft.kind === "shifts") {
    if (!clock(draft.start)) {
      return "Start is a 24-hour time, like 06:30.";
    }
    if (seconds(draft.minutes) < 1) {
      return "Length must be at least one minute.";
    }
  }
  if (draft.kind === "calendars") {
    const parsed = parseBreaks(draft.breaks);
    if (!parsed.ok) {
      return `A break needs a name and two times: ${parsed.line}`;
    }
  }
  return null;
}

export function RecordEditor({
  users,
  queues,
  stations,
  andons,
  lines,
  channels,
  shifts,
  calendars,
  onSaved,
  kinds = [
    "queues",
    "stations",
    "andons",
    "lines",
    "channels",
    "users",
    "shifts",
    "calendars",
  ],
  title = "Records",
}: {
  users: User[];
  queues: Queue[];
  stations: Station[];
  andons: Andon[];
  lines: Line[];
  channels: Channel[];
  shifts: Shift[];
  calendars: BreakCalendar[];
  onSaved: () => Promise<void>;
  kinds?: Kind[];
  title?: string;
}) {
  const [kind, setKind] = useState<Kind>(kinds[0]);
  const [draft, setDraft] = useState<Draft>(blank(kinds[0]));
  const [pane, setPane] = useState<"edit" | "history">("edit");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function pick(next: Kind) {
    setKind(next);
    setDraft(blank(next));
    setPane("edit");
    setError(null);
  }

  async function save() {
    const message = problem(draft);
    if (message) {
      setError(message);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await adminSave(draft.kind, draft.id, bodyOf(draft));
      await onSaved();
      setDraft(blank(draft.kind));
      setPane("edit");
    } catch (err) {
      setError(errorMessage(err, "Could not save."));
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (draft.id === "" || busy) {
      return;
    }
    if (
      !window.confirm(
        `Delete ${draft.kind === "users" ? draft.email : draft.name}?`,
      )
    ) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await adminDelete(draft.kind, draft.id);
      await onSaved();
      setDraft(blank(draft.kind));
      setPane("edit");
    } catch (err) {
      setError(errorMessage(err, "Could not delete."));
    } finally {
      setBusy(false);
    }
  }

  const records =
    kind === "users"
      ? users.map((item) => ({
          id: item.id,
          label: item.name || item.email,
          open: () => setDraft(fromUser(item)),
        }))
      : kind === "queues"
        ? queues.map((item) => ({
            id: item.id,
            label: item.name,
            open: () => setDraft(fromQueue(item)),
          }))
        : kind === "stations"
          ? stations.map((item) => ({
              id: item.id,
              label: item.name,
              open: () => setDraft(fromStation(item)),
            }))
          : kind === "andons"
            ? andons.map((item) => ({
                id: item.id,
                label: item.name,
                open: () => setDraft(fromAndon(item)),
              }))
            : kind === "lines"
              ? lines.map((item) => ({
                  id: item.id,
                  label: item.name,
                  open: () => setDraft(fromLine(item)),
                }))
              : kind === "channels"
                ? channels.map((item) => ({
                    id: item.id,
                    label: item.name,
                    open: () => setDraft(fromChannel(item)),
                  }))
                : kind === "shifts"
                  ? shifts.map((item) => ({
                      id: item.id,
                      label: item.name,
                      open: () => setDraft(fromShift(item)),
                    }))
                  : calendars.map((item) => ({
                      id: item.id,
                      label: item.name,
                      open: () => setDraft(fromCalendar(item)),
                    }));

  return (
    <section className="flex flex-col gap-4 rounded-2xl border border-line bg-card p-4">
      <h2 className="text-3xl">{title}</h2>
      <div
        className="flex flex-wrap gap-2"
        role="tablist"
        aria-label="Record type"
      >
        {kinds.length > 1 &&
          kinds.map((item) => (
            <button
              key={item}
              type="button"
              role="tab"
              aria-selected={kind === item}
              onClick={() => pick(item)}
              className={kind === item ? "kiosk-chip" : "kiosk-secondary"}
              style={kind === item ? { minHeight: 44 } : { minHeight: 44 }}
            >
              {item[0].toUpperCase() + item.slice(1)}
            </button>
          ))}
      </div>

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            setDraft(blank(kind));
            setPane("edit");
            setError(null);
          }}
        >
          New
        </Button>
        {records.map((record) => (
          <Button
            key={record.id}
            type="button"
            variant={draft.id === record.id ? "default" : "secondary"}
            onClick={() => {
              record.open();
              setError(null);
            }}
          >
            {record.label}
          </Button>
        ))}
      </div>

      {draft.id ? (
        <div
          className="flex flex-wrap gap-2"
          role="tablist"
          aria-label="This record"
        >
          <button
            type="button"
            role="tab"
            aria-selected={pane === "edit"}
            className={pane === "edit" ? "kiosk-chip" : "kiosk-secondary"}
            onClick={() => setPane("edit")}
          >
            Edit
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={pane === "history"}
            className={pane === "history" ? "kiosk-chip" : "kiosk-secondary"}
            onClick={() => setPane("history")}
          >
            History
          </button>
        </div>
      ) : null}

      {pane === "history" && draft.id ? (
        <RecordHistory collection={draft.kind} id={draft.id} />
      ) : null}

      {pane === "edit" ? (
        <form
          className="flex max-w-xl flex-col gap-4"
          onSubmit={(event) => {
            event.preventDefault();
            void save();
          }}
        >
          {draft.kind === "users" ? (
            <UserFields draft={draft} queues={queues} onChange={setDraft} />
          ) : null}
          {draft.kind === "queues" ? (
            <QueueFields
              draft={draft}
              calendars={calendars}
              onChange={setDraft}
            />
          ) : null}
          {draft.kind === "stations" ? (
            <StationFields
              draft={draft}
              queues={queues}
              andons={andons}
              lines={lines}
              onChange={setDraft}
            />
          ) : null}
          {draft.kind === "andons" ? (
            <AndonFields
              draft={draft}
              queues={queues}
              stations={stations}
              onChange={setDraft}
            />
          ) : null}
          {draft.kind === "lines" ? (
            <LineFields draft={draft} stations={stations} onChange={setDraft} />
          ) : null}
          {draft.kind === "channels" ? (
            <ChannelFields
              draft={draft}
              stations={stations}
              onChange={setDraft}
            />
          ) : null}
          {draft.kind === "shifts" ? (
            <ShiftFields draft={draft} onChange={setDraft} />
          ) : null}
          {draft.kind === "calendars" ? (
            <CalendarFields draft={draft} onChange={setDraft} />
          ) : null}
          {error ? (
            <p role="alert" className="alert-bad text-base font-semibold">
              {error}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={busy}>
              {busy ? "Saving…" : draft.id ? "Save" : "Create"}
            </Button>
            {draft.id ? (
              <Button
                type="button"
                variant="destructive"
                disabled={busy}
                onClick={() => void remove()}
              >
                Delete
              </Button>
            ) : null}
          </div>
        </form>
      ) : null}
      <p className="text-base text-ink-muted">
        Queue timers here are the warning and escalation seconds, not the job
        stopwatches. An empty break calendar means the plant shifts only.
      </p>
    </section>
  );
}

function UserFields({
  draft,
  queues,
  onChange,
}: {
  draft: UserDraft;
  queues: Queue[];
  onChange: (draft: UserDraft) => void;
}) {
  return (
    <>
      <Field label="Email">
        <Input
          value={draft.email}
          onChange={(event) =>
            onChange({ ...draft, email: event.target.value })
          }
          autoComplete="off"
        />
      </Field>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Check
        label="Active"
        checked={draft.active}
        onChange={(active) => onChange({ ...draft, active })}
      />
      <Checks
        legend="Roles"
        options={ROLES.map((role) => ({ id: role, name: role }))}
        selected={draft.roles}
        onToggle={(id) =>
          onChange({ ...draft, roles: toggleId(draft.roles, id) })
        }
      />
      <Checks
        legend="Queues"
        options={queues.map((queue) => ({ id: queue.id, name: queue.name }))}
        selected={draft.queueIds}
        onToggle={(id) =>
          onChange({ ...draft, queueIds: toggleId(draft.queueIds, id) })
        }
      />
    </>
  );
}

function QueueFields({
  draft,
  calendars,
  onChange,
}: {
  draft: QueueDraft;
  calendars: BreakCalendar[];
  onChange: (draft: QueueDraft) => void;
}) {
  const known = calendars.some((calendar) => calendar.id === draft.calendarId);
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Break calendar">
        <select
          value={draft.calendarId}
          onChange={(event) =>
            onChange({ ...draft, calendarId: event.target.value })
          }
          className="h-12 rounded-[10px] border border-stroke bg-control px-3 text-base text-ink"
        >
          <option value="">Shifts only</option>
          {draft.calendarId !== "" && !known ? (
            <option value={draft.calendarId}>{draft.calendarId}</option>
          ) : null}
          {calendars.map((calendar) => (
            <option key={calendar.id} value={calendar.id}>
              {calendar.name}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Reasons, one per line">
        <Area
          value={draft.reasons}
          onChange={(reasons) => onChange({ ...draft, reasons })}
        />
      </Field>
      <Field label="Results, one per line">
        <Area
          value={draft.results}
          onChange={(results) => onChange({ ...draft, results })}
        />
      </Field>
      <Check
        label="Reason required"
        checked={draft.reasonRequired}
        onChange={(reasonRequired) => onChange({ ...draft, reasonRequired })}
      />
      <Check
        label="Result required"
        checked={draft.resultRequired}
        onChange={(resultRequired) => onChange({ ...draft, resultRequired })}
      />
      <Check
        label="More than one open request"
        checked={draft.multipleAllowed}
        onChange={(multipleAllowed) => onChange({ ...draft, multipleAllowed })}
      />
      <Check
        label="Station may cancel"
        checked={draft.cancelAllowed}
        onChange={(cancelAllowed) => onChange({ ...draft, cancelAllowed })}
      />
      <Field label="Waiting warning, seconds">
        <Input
          inputMode="numeric"
          value={draft.waitingWarnAfter}
          onChange={(event) =>
            onChange({ ...draft, waitingWarnAfter: event.target.value })
          }
        />
      </Field>
      <Field label="Assigned warning, seconds">
        <Input
          inputMode="numeric"
          value={draft.assignedWarnAfter}
          onChange={(event) =>
            onChange({ ...draft, assignedWarnAfter: event.target.value })
          }
        />
      </Field>
      <Field label="Escalate after, seconds">
        <Input
          inputMode="numeric"
          value={draft.autoEscalateAfter}
          onChange={(event) =>
            onChange({ ...draft, autoEscalateAfter: event.target.value })
          }
        />
      </Field>
      <Field label="New request addresses, one per line">
        <Area
          value={draft.notify0}
          onChange={(notify0) => onChange({ ...draft, notify0 })}
        />
      </Field>
      <Field label="Overdue addresses, one per line">
        <Area
          value={draft.notify1}
          onChange={(notify1) => onChange({ ...draft, notify1 })}
        />
      </Field>
      <Field label="Escalated addresses, one per line">
        <Area
          value={draft.notify2}
          onChange={(notify2) => onChange({ ...draft, notify2 })}
        />
      </Field>
    </>
  );
}

function LineFields({
  draft,
  stations,
  onChange,
}: {
  draft: LineDraft;
  stations: Station[];
  onChange: (draft: LineDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Order">
        <Input
          inputMode="numeric"
          value={draft.order}
          onChange={(event) =>
            onChange({ ...draft, order: event.target.value })
          }
        />
      </Field>
      <Checks
        legend="Stations"
        options={stations.map((station) => ({
          id: station.id,
          name: station.name,
        }))}
        selected={draft.stationIds}
        onToggle={(id) =>
          onChange({ ...draft, stationIds: toggleId(draft.stationIds, id) })
        }
      />
    </>
  );
}

function ChannelFields({
  draft,
  stations,
  onChange,
}: {
  draft: ChannelDraft;
  stations: Station[];
  onChange: (draft: ChannelDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Instruction">
        <Area
          value={draft.body}
          onChange={(body) => onChange({ ...draft, body })}
        />
      </Field>
      <Checks
        legend="Stations"
        options={stations.map((station) => ({
          id: station.id,
          name: station.name,
        }))}
        selected={draft.stationIds}
        onToggle={(id) =>
          onChange({ ...draft, stationIds: toggleId(draft.stationIds, id) })
        }
      />
    </>
  );
}

function ShiftFields({
  draft,
  onChange,
}: {
  draft: ShiftDraft;
  onChange: (draft: ShiftDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Start">
        <Input
          value={draft.start}
          onChange={(event) =>
            onChange({ ...draft, start: event.target.value })
          }
          placeholder="06:30"
        />
      </Field>
      <Field label="Length, minutes">
        <Input
          inputMode="numeric"
          value={draft.minutes}
          onChange={(event) =>
            onChange({ ...draft, minutes: event.target.value })
          }
        />
      </Field>
      <Checks
        legend="Days"
        options={WEEK}
        selected={draft.days}
        onToggle={(id) =>
          onChange({ ...draft, days: toggleId(draft.days, id) })
        }
      />
    </>
  );
}

function CalendarFields({
  draft,
  onChange,
}: {
  draft: CalendarDraft;
  onChange: (draft: CalendarDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Checks
        legend="Days"
        options={WEEK}
        selected={draft.days}
        onToggle={(id) =>
          onChange({ ...draft, days: toggleId(draft.days, id) })
        }
      />
      <Field label="Breaks, one per line">
        <Area
          value={draft.breaks}
          onChange={(breaks) => onChange({ ...draft, breaks })}
        />
      </Field>
      <p className="text-base text-ink-muted">
        Each line is a name, a start, and an end. Example: Lunch 11:45 12:15
      </p>
    </>
  );
}

function StationFields({
  draft,
  queues,
  andons,
  lines: allLines,
  onChange,
}: {
  draft: StationDraft;
  queues: Queue[];
  andons: Andon[];
  lines: Line[];
  onChange: (draft: StationDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Line">
        <select
          value={draft.lineId}
          onChange={(event) =>
            onChange({ ...draft, lineId: event.target.value })
          }
          className="h-12 rounded-[10px] border border-stroke bg-control px-3 text-base text-ink"
        >
          <option value="">No line</option>
          {lineOptions(allLines, draft.lineId).map((option) => (
            <option key={option.id} value={option.id}>
              {option.label}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Order">
        <Input
          inputMode="numeric"
          value={draft.order}
          onChange={(event) =>
            onChange({ ...draft, order: event.target.value })
          }
        />
      </Field>
      <Check
        label="Require a confirm step"
        checked={draft.requireConfirm}
        onChange={(requireConfirm) => onChange({ ...draft, requireConfirm })}
      />
      <Checks
        legend="Queues this station can call. None means any queue."
        options={queues.map((queue) => ({ id: queue.id, name: queue.name }))}
        selected={draft.queueIds}
        onToggle={(id) =>
          onChange({ ...draft, queueIds: toggleId(draft.queueIds, id) })
        }
      />
      <Checks
        legend="Andons"
        options={andons.map((andon) => ({ id: andon.id, name: andon.name }))}
        selected={draft.andonIds}
        onToggle={(id) =>
          onChange({ ...draft, andonIds: toggleId(draft.andonIds, id) })
        }
      />
    </>
  );
}

function AndonFields({
  draft,
  queues,
  stations,
  onChange,
}: {
  draft: AndonDraft;
  queues: Queue[];
  stations: Station[];
  onChange: (draft: AndonDraft) => void;
}) {
  return (
    <>
      <Field label="Name">
        <Input
          value={draft.name}
          onChange={(event) => onChange({ ...draft, name: event.target.value })}
        />
      </Field>
      <Field label="Govee device">
        <Input
          value={draft.goveeDevice}
          onChange={(event) =>
            onChange({ ...draft, goveeDevice: event.target.value })
          }
        />
      </Field>
      <Field label="Govee model">
        <Input
          value={draft.goveeModel}
          onChange={(event) =>
            onChange({ ...draft, goveeModel: event.target.value })
          }
        />
      </Field>
      <p className="text-base text-ink-muted">
        Light is {draft.state || "green"}. The scheduler sets it from open
        tickets.
      </p>
      <Checks
        legend="Stations"
        options={stations.map((station) => ({
          id: station.id,
          name: station.name,
        }))}
        selected={draft.stationIds}
        onToggle={(id) =>
          onChange({ ...draft, stationIds: toggleId(draft.stationIds, id) })
        }
      />
      <Checks
        legend="Queues"
        options={queues.map((queue) => ({ id: queue.id, name: queue.name }))}
        selected={draft.queueIds}
        onToggle={(id) =>
          onChange({ ...draft, queueIds: toggleId(draft.queueIds, id) })
        }
      />
    </>
  );
}

function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <Label className="flex-col items-stretch gap-1">
      {label}
      {children}
    </Label>
  );
}

function Area({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  return (
    <textarea
      value={value}
      onChange={(event) => onChange(event.target.value)}
      rows={4}
      className="min-h-24 w-full rounded-[10px] border border-stroke bg-control px-3 py-2 text-base text-ink"
    />
  );
}

function Check({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="flex min-h-11 items-center gap-3 text-base font-semibold">
      <input
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
      />
      {label}
    </label>
  );
}

function Checks({
  legend,
  options,
  selected,
  onToggle,
}: {
  legend: string;
  options: { id: string; name: string }[];
  selected: string[];
  onToggle: (id: string) => void;
}) {
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-base font-semibold text-navy">{legend}</legend>
      {options.length === 0 ? (
        <p className="text-base text-ink-muted">None yet.</p>
      ) : null}
      {options.map((option) => (
        <label
          key={option.id}
          className="flex min-h-11 items-center gap-3 text-base"
        >
          <input
            type="checkbox"
            checked={selected.includes(option.id)}
            onChange={() => onToggle(option.id)}
          />
          {option.name}
        </label>
      ))}
    </fieldset>
  );
}
