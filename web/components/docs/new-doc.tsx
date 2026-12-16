"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { FilePicker } from "@/components/files/file-picker";
import { errorMessage } from "@/lib/api/client";
import {
  dueDateIn,
  listRoutes,
  submitDoc,
  uploadDocFile,
  type DocRoute,
} from "@/lib/docs/docs";
import { targetLabel } from "@/lib/flows/flows";
import { Card, maroon } from "./ui";

export function NewDoc() {
  const router = useRouter();
  const [routes, setRoutes] = useState<DocRoute[] | null>(null);
  const [routeId, setRouteId] = useState("");
  const [title, setTitle] = useState("");
  const [note, setNote] = useState("");
  const [due, setDue] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  useEffect(() => {
    listRoutes().then(
      (r) => {
        setRoutes(r);
        if (r.length === 1) setRouteId(r[0].id);
      },
      (e) => setErr(errorMessage(e, "Could not load routes.")),
    );
  }, []);
  const route = routes?.find((r) => r.id === routeId);
  useEffect(() => {
    setDue(route?.defaultDueDays ? dueDateIn(route.defaultDueDays) : "");
  }, [route]);

  async function send() {
    setBusy(true);
    setErr("");
    try {
      const d = await submitDoc({ title, note, routeId, dueDate: due });
      for (const f of files) await uploadDocFile(d.id, f);
      router.push(`/docs/${d.id}`);
    } catch (e) {
      setErr(errorMessage(e, "Could not send."));
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void send();
      }}
      className="grid gap-5 lg:grid-cols-[1fr_20rem]"
    >
      <Card className="flex flex-col gap-4">
        <h2 className="text-xl font-semibold">Send a document for approval</h2>
        {err ? (
          <p className="rounded-md bg-red-50 p-2 text-sm text-red-900">{err}</p>
        ) : null}
        <label className="flex flex-col gap-1 text-sm">
          Route
          <select
            value={routeId}
            onChange={(e) => setRouteId(e.target.value)}
            className={maroon.field}
            required
          >
            <option value="">
              {routes?.length === 0
                ? "No routes yet — an admin sets them up"
                : "Choose…"}
            </option>
            {routes?.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
          {route?.description ? (
            <span className="text-muted-foreground">{route.description}</span>
          ) : null}
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Title
          <input
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            className={maroon.field}
            placeholder="e.g. Deviation — lot 24-1187 seal width"
            required
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Due (optional)
          <input
            type="date"
            value={due}
            min={dueDateIn(0)}
            onChange={(e) => setDue(e.target.value)}
            className={`${maroon.field} w-48`}
          />
          <span className="text-muted-foreground">
            Whoever has it gets a heads-up the day before, then a daily overdue
            note (you&apos;re copied).
          </span>
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Note to approvers (optional)
          <textarea
            rows={4}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            className={maroon.field}
          />
        </label>
        <div className="text-sm">
          <p className="mb-1">The document</p>
          <FilePicker files={files} onChange={setFiles} />
        </div>
        <button
          type="submit"
          disabled={busy || !routeId || !title.trim()}
          className={`${maroon.btn} self-start`}
        >
          {busy ? "Sending…" : "Send for approval"}
        </button>
      </Card>
      <Card className="self-start">
        <h3 className="mb-2 font-semibold">Where it goes</h3>
        {route ? (
          <ol className="flex flex-col gap-3 text-sm">
            {route.steps.map((s, i) => (
              <li key={i} className="flex gap-3">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-[#7A1F2B] text-xs font-bold text-white">
                  {i + 1}
                </span>
                <div>
                  <p className="font-medium">{s.label || `Step ${i + 1}`}</p>
                  <p className="text-muted-foreground">
                    {s.mode === "all" ? "All of: " : "Any one of: "}
                    {s.approvers.map((a) => targetLabel(a)).join(", ")}
                  </p>
                </div>
              </li>
            ))}
            <li className="text-muted-foreground">
              Then you&apos;re told it&apos;s approved. A rejection at any step
              comes back to you with the reason.
            </li>
          </ol>
        ) : (
          <p className="text-sm text-muted-foreground">
            Pick a route to see the steps.
          </p>
        )}
      </Card>
    </form>
  );
}
