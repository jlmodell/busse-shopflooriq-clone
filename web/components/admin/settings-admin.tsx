"use client";

import { useEffect, useState } from "react";
import { errorMessage } from "@/lib/api/client";
import type { PlantSettings } from "@/lib/api/types";
import {
  loadPlantSettings,
  savePlantSettings,
  testActivity,
} from "@/lib/settings/settings";

const ZONES = [
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Phoenix",
  "America/Los_Angeles",
  "America/Anchorage",
  "Pacific/Honolulu",
  "UTC",
];

export function SettingsAdmin() {
  const [s, setS] = useState<PlantSettings | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [now, setNow] = useState(new Date());
  useEffect(() => {
    loadPlantSettings(true).then(setS, (e) =>
      setMsg({ ok: false, text: errorMessage(e, "Could not load.") }),
    );
    const t = window.setInterval(() => setNow(new Date()), 1000);
    return () => window.clearInterval(t);
  }, []);
  if (!s) return <p>{msg?.text ?? "Loading…"}</p>;

  let preview = "";
  try {
    preview = now.toLocaleString("en-US", {
      timeZone: s.timeZone,
      dateStyle: "full",
      timeStyle: "medium",
    });
  } catch {
    preview = "Unknown time zone";
  }
  const all =
    (
      Intl as unknown as { supportedValuesOf?: (k: string) => string[] }
    ).supportedValuesOf?.("timeZone") ?? ZONES;

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        setMsg(null);
        savePlantSettings(s).then(
          (x) => {
            setS(x);
            setMsg({
              ok: true,
              text: "Saved. Shifts, breaks, escalation clocks and every screen now use this time zone.",
            });
          },
          (err) =>
            setMsg({ ok: false, text: errorMessage(err, "Could not save.") }),
        );
      }}
      className="flex max-w-xl flex-col gap-4"
    >
      <h1 className="text-2xl font-medium">Plant settings</h1>
      {msg ? (
        <p
          role={msg.ok ? "status" : "alert"}
          className={`rounded-md p-2 text-sm ${msg.ok ? "bg-green-100 text-green-900" : "bg-red-50 text-red-900"}`}
        >
          {msg.text}
        </p>
      ) : null}
      <label className="flex flex-col gap-1 text-sm">
        Plant name
        <input
          value={s.plantName}
          onChange={(e) => setS({ ...s, plantName: e.target.value })}
          className="rounded-md border bg-background px-2 py-1.5"
        />
      </label>
      <label className="flex flex-col gap-1 text-sm">
        Time zone — everything runs on this: shifts, breaks, escalation timers,
        job timers, and the clocks and times on every screen
        <select
          value={s.timeZone}
          onChange={(e) => setS({ ...s, timeZone: e.target.value })}
          className="rounded-md border bg-background px-2 py-1.5"
        >
          <optgroup label="Common">
            {ZONES.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </optgroup>
          <optgroup label="All">
            {all
              .filter((z) => !ZONES.includes(z))
              .map((z) => (
                <option key={z} value={z}>
                  {z}
                </option>
              ))}
          </optgroup>
        </select>
      </label>
      <fieldset className="flex flex-col gap-2 rounded-md border p-3 text-sm">
        <legend className="px-1 font-medium">Discord activity log</legend>
        <p className="text-muted-foreground">
          A running log of every request (raised, accepted, escalated, done)
          plus server up/down notices, posted to a Discord channel. Status:{" "}
          <b>{s.activityWebhookSet ? "on" : "off"}</b>. If nothing is set here,
          it uses the IT alerts webhook from the server&apos;s .env.
        </p>
        <input
          type="url"
          value={s.activityWebhook ?? ""}
          onChange={(e) => setS({ ...s, activityWebhook: e.target.value })}
          placeholder={
            s.activityWebhookSet
              ? "Webhook set — paste a new one to change it"
              : "https://discord.com/api/webhooks/…"
          }
          className="rounded-md border bg-background px-2 py-1.5"
        />
        <div className="flex gap-2">
          <button
            type="button"
            disabled={!s.activityWebhookSet}
            onClick={() =>
              testActivity().then(
                () =>
                  setMsg({
                    ok: true,
                    text: "Test sent — check the Discord channel.",
                  }),
                (err) =>
                  setMsg({
                    ok: false,
                    text: errorMessage(err, "Discord didn't accept it."),
                  }),
              )
            }
            className="rounded-md border px-3 py-1.5 disabled:opacity-50"
          >
            Send test
          </button>
          <button
            type="button"
            onClick={() => setS({ ...s, activityWebhook: "off" })}
            className="rounded-md border px-3 py-1.5"
          >
            Turn off (on save)
          </button>
        </div>
      </fieldset>
      <p className="rounded-md bg-muted p-3 text-sm">
        Plant time now: <b>{preview}</b>
      </p>
      <button
        type="submit"
        className="self-start rounded-md bg-teal-700 px-4 py-2 font-medium text-white"
      >
        Save
      </button>
    </form>
  );
}
