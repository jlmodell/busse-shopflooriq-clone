"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { StationColors } from "./station-colors";
import { RecordEditor } from "@/components/admin/record-editor";
import {
  adminList,
  errorMessage,
  listAndons,
  listCalendars,
  listQueues,
  listShifts,
  listStations,
  issueLoginCode,
  me,
  pairStation,
  testAndon,
  type Pairing,
} from "@/lib/api/client";
import {
  ApiError,
  type Andon,
  type BreakCalendar,
  type Channel,
  type Line,
  type Queue,
  type Shift,
  type Station,
  type User,
} from "@/lib/api/types";
import { plantTime } from "@/lib/settings/settings";

const DOT: Record<string, string> = {
  green: "bg-saved",
  yellow: "bg-lamp-amber",
  red: "bg-bad-line",
  off: "bg-sand",
};

type Loaded = {
  stations: Station[];
  andons: Andon[];
  queues: Queue[];
  users: User[];
  shifts: Shift[];
  calendars: BreakCalendar[];
  lines: Line[];
  channels: Channel[];
};

export type AdminSection = "access" | "stations" | "lights" | "hours";

const TITLES: Record<AdminSection, string> = {
  access: "Sign-in & tablets",
  stations: "Stations, lines & channels",
  lights: "Andon lights",
  hours: "Shifts & breaks",
};

export function AdminScreen({ section }: { section: AdminSection }) {
  const [data, setData] = useState<Loaded | null>(null);
  const [state, setState] = useState<
    "loading" | "signedOut" | "forbidden" | "ready" | "error"
  >("loading");
  const [error, setError] = useState("");
  const [stationId, setStationId] = useState("");
  const [pairing, setPairing] = useState<
    (Pairing & { station: string }) | null
  >(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [codeUser, setCodeUser] = useState("");
  const [issued, setIssued] = useState<{
    name: string;
    code: string;
    expiresAt: string;
  } | null>(null);

  const load = async () => {
    const [
      stations,
      andons,
      queues,
      users,
      shifts,
      calendars,
      lines,
      channels,
    ] = await Promise.all([
      listStations(),
      listAndons(),
      listQueues(),
      adminList<User>("users"),
      listShifts(),
      listCalendars(),
      adminList<Line>("lines"),
      adminList<Channel>("channels"),
    ]);
    setData({
      stations: [...stations].sort((a, b) => a.name.localeCompare(b.name)),
      andons: [...andons].sort((a, b) => a.name.localeCompare(b.name)),
      queues,
      users: [...users].sort((a, b) => a.name.localeCompare(b.name)),
      shifts: [...shifts].sort((a, b) => a.name.localeCompare(b.name)),
      calendars: [...calendars].sort((a, b) => a.name.localeCompare(b.name)),
      lines: [...lines].sort(
        (a, b) => a.order - b.order || a.name.localeCompare(b.name),
      ),
      channels: [...channels].sort((a, b) => a.name.localeCompare(b.name)),
    });
  };

  useEffect(() => {
    (async () => {
      try {
        const session = await me();
        if (!session.user?.roles.includes("admin")) {
          setState("forbidden");
          return;
        }
        await load();
        setState("ready");
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) {
          setState("signedOut");
          return;
        }
        setError(errorMessage(err, "Could not load admin data."));
        setState("error");
      }
    })();
  }, []);

  // Andon colors change as tickets move; refresh every 10 s while open.
  useEffect(() => {
    if (state !== "ready") return;
    const id = window.setInterval(
      () => void load().catch(() => undefined),
      10_000,
    );
    return () => window.clearInterval(id);
  }, [state]);

  async function pair() {
    if (!data || !stationId) return;
    setMsg(null);
    try {
      const p = await pairStation(stationId);
      setPairing({
        ...p,
        station:
          data.stations.find((s) => s.id === stationId)?.name ?? stationId,
      });
    } catch (err) {
      setMsg(errorMessage(err, "Could not create a pairing code."));
    }
  }

  async function test(a: Andon) {
    setMsg(null);
    try {
      await testAndon(a.id);
      setMsg(`${a.name}: flashing red for 10 seconds.`);
    } catch (err) {
      setMsg(`${a.name}: ${errorMessage(err, "test failed")}`);
    }
  }

  if (state === "loading")
    return (
      <Frame>
        <p className="text-muted-foreground">Loading…</p>
      </Frame>
    );
  if (state === "signedOut")
    return (
      <Frame>
        <p>
          You are signed out.{" "}
          <Link className="underline" href="/login">
            Sign in
          </Link>
          .
        </p>
      </Frame>
    );
  if (state === "forbidden")
    return (
      <Frame>
        <p>Admin access only.</p>
      </Frame>
    );
  if (state === "error" || !data)
    return (
      <Frame>
        <p role="alert" className="text-destructive">
          {error}
        </p>
      </Frame>
    );

  const qName = (id: string) =>
    data.queues.find((q) => q.id === id)?.name ?? id;

  return (
    <Frame>
      <h1 className="text-2xl font-medium">{TITLES[section]}</h1>
      {msg && (
        <p role="status" className="rounded-md bg-muted px-3 py-2 text-sm">
          {msg}
        </p>
      )}

      {section === "access" && (
        <section className="flex flex-col gap-3 rounded-lg border p-4">
          <h2 className="text-lg font-medium">Sign-in code (email down)</h2>
          <p className="text-sm text-muted-foreground">
            During an internet outage sign-in emails can&apos;t go out. Pick the
            person, read them the code; they enter it on the sign-in page
            (&quot;I have a code&quot;). Valid 10 minutes, one use. Every code
            issued is recorded in the audit log.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <select
              aria-label="Person"
              className="h-9 min-w-64 rounded-lg border border-input bg-background px-2 text-sm"
              value={codeUser}
              onChange={(e) => setCodeUser(e.target.value)}
            >
              <option value="">Choose a person…</option>
              {data.users
                .filter((u) => u.active)
                .map((u) => (
                  <option key={u.id} value={u.id}>
                    {u.name} ({u.email})
                  </option>
                ))}
            </select>
            <Button
              disabled={!codeUser}
              onClick={() => {
                setMsg(null);
                issueLoginCode(codeUser)
                  .then((r) =>
                    setIssued({
                      name:
                        data.users.find((u) => u.id === codeUser)?.name ?? "",
                      ...r,
                    }),
                  )
                  .catch((err) =>
                    setMsg(errorMessage(err, "Could not issue a code.")),
                  );
              }}
            >
              Issue code
            </Button>
          </div>
          {issued && (
            <div className="rounded-lg bg-muted p-4">
              <p className="text-sm text-muted-foreground">
                Sign-in code for {issued.name}
              </p>
              <p className="font-mono text-4xl tracking-widest">
                {issued.code}
              </p>
              <p className="text-xs text-muted-foreground">
                Expires {plantTime(issued.expiresAt)}
              </p>
            </div>
          )}
        </section>
      )}

      {section === "access" && (
        <section className="flex flex-col gap-3 rounded-lg border p-4">
          <h2 className="text-lg font-medium">Pair a station PC or tablet</h2>
          <p className="text-sm text-muted-foreground">
            Pick the station, then on the tablet open the link (or go to{" "}
            <code>/kiosk</code> and enter the code). Codes work once and expire
            in 15 minutes. The tablet stays signed in for a year.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <select
              aria-label="Station"
              className="h-9 min-w-64 rounded-lg border border-input bg-background px-2 text-sm"
              value={stationId}
              onChange={(e) => setStationId(e.target.value)}
            >
              <option value="">Choose a station…</option>
              {data.stations.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>
            <Button onClick={() => void pair()} disabled={!stationId}>
              Create pairing code
            </Button>
          </div>
          {pairing && (
            <div className="rounded-lg bg-muted p-4">
              <p className="text-sm text-muted-foreground">
                Pairing code for {pairing.station}
              </p>
              <p className="font-mono text-4xl tracking-widest">
                {pairing.code}
              </p>
              <p className="mt-2 break-all text-sm">
                <a className="underline" href={pairing.url}>
                  {pairing.url}
                </a>
              </p>
              <p className="text-xs text-muted-foreground">
                Expires {plantTime(pairing.expiresAt)}
              </p>
            </div>
          )}
        </section>
      )}

      {section === "lights" && (
        <section className="flex flex-col gap-3 rounded-lg border p-4">
          <h2 className="text-lg font-medium">Status &amp; test</h2>
          <ul className="divide-y">
            {data.andons.map((a) => (
              <li
                key={a.id}
                className="flex flex-wrap items-center justify-between gap-2 py-2"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span
                    aria-label={a.state}
                    className={`inline-block size-4 rounded-full ${DOT[a.state] ?? DOT.off}`}
                  />
                  <div className="min-w-0">
                    <p className="font-medium">{a.name}</p>
                    <p className="text-xs text-muted-foreground">
                      {a.goveeDevice
                        ? `${a.goveeModel} · ${a.goveeDevice}`
                        : "No Govee light (screen only)"}
                      {a.queueIds?.length
                        ? ` · ${a.queueIds.map(qName).join(", ")}`
                        : ""}
                    </p>
                  </div>
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!a.goveeDevice}
                  onClick={() => void test(a)}
                >
                  Test light
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}

      {section === "stations" && <StationColors />}

      {section !== "access" && (
        <RecordEditor
          key={section}
          kinds={
            section === "stations"
              ? ["stations", "lines", "channels"]
              : section === "lights"
                ? ["andons"]
                : ["shifts", "calendars"]
          }
          title={
            section === "stations"
              ? "Edit"
              : section === "lights"
                ? "Edit lights"
                : "Edit"
          }
          users={data.users}
          queues={data.queues}
          stations={data.stations}
          andons={data.andons}
          shifts={data.shifts}
          calendars={data.calendars}
          lines={data.lines}
          channels={data.channels}
          onSaved={load}
        />
      )}
    </Frame>
  );
}

function Frame({ children }: { children: React.ReactNode }) {
  return <div className="flex w-full flex-col gap-4">{children}</div>;
}
