"use client";

import { useEffect, useRef, useState } from "react";
import { errorMessage, me } from "@/lib/api/client";
import {
  decide,
  getDoc,
  isWaitingOn,
  progress,
  stepLabel,
  uploadDocFile,
  who,
  withdraw,
  type Doc,
} from "@/lib/docs/docs";
import { ACCEPT, fileUrl, isImage, prettySize } from "@/lib/files/files";
import { targetLabel } from "@/lib/flows/flows";
import { plantTime } from "@/lib/settings/settings";
import { Card, StatusPill, maroon } from "./ui";

const VERB: Record<string, string> = {
  approve: "approved",
  reject: "rejected",
  comment: "commented",
  withdraw: "withdrew it",
  escalated: "escalated to",
  reminded: "sent a reminder",
};

export function DocView({ id }: { id: string }) {
  const [doc, setDoc] = useState<Doc | null>(null);
  const [user, setUser] = useState<{
    id: string;
    email: string;
    roles: string[];
  } | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const fileInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    me().then(
      (m) => m.user && setUser(m.user),
      () => undefined,
    );
    const load = () =>
      getDoc(id).then(setDoc, (e) =>
        setErr(errorMessage(e, "Could not load.")),
      );
    void load();
    const t = window.setInterval(load, 15_000);
    return () => window.clearInterval(t);
  }, [id]);

  if (!doc) return <p>{err || "Loading…"}</p>;
  const mine = user?.id === doc.createdBy;
  const myTurn = isWaitingOn(doc, user?.email);
  const steps = progress(doc);

  async function run(f: () => Promise<Doc>, clear = true) {
    setBusy(true);
    setErr("");
    try {
      setDoc(await f());
      if (clear) setNote("");
    } catch (e) {
      setErr(errorMessage(e, "That didn't work."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="grid gap-5 lg:grid-cols-[1fr_20rem]">
      <div className="flex flex-col gap-5">
        <Card className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <StatusPill status={doc.status} />
            <h2 className="text-2xl font-semibold">{doc.title}</h2>
          </div>
          <p className="text-sm text-muted-foreground">
            {doc.routeName} · sent by {doc.createdName} ·{" "}
            {plantTime(doc.createdAt, {
              dateStyle: "medium",
              timeStyle: "short",
            })}
          </p>
          {doc.note ? <p className="whitespace-pre-wrap">{doc.note}</p> : null}
          <div className="flex flex-wrap items-center gap-2">
            {doc.files.map((f) =>
              isImage(f) ? (
                <a
                  key={f.id}
                  href={fileUrl(f.id)}
                  target="_blank"
                  rel="noreferrer"
                  title={f.name}
                >
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={fileUrl(f.id)}
                    alt={f.name}
                    className="size-20 rounded-md border object-cover"
                  />
                </a>
              ) : (
                <a
                  key={f.id}
                  href={fileUrl(f.id)}
                  target="_blank"
                  rel="noreferrer"
                  className={maroon.ghost}
                >
                  📄 {f.name}{" "}
                  <span className="text-muted-foreground">
                    {prettySize(f.size)}
                  </span>
                </a>
              ),
            )}
            <input
              ref={fileInput}
              type="file"
              multiple
              accept={ACCEPT}
              className="hidden"
              onChange={(e) => {
                const list = Array.from(e.target.files ?? []);
                e.target.value = "";
                void run(async () => {
                  let d = doc;
                  for (const f of list) d = await uploadDocFile(doc.id, f);
                  return d;
                }, false);
              }}
            />
            <button
              type="button"
              onClick={() => fileInput.current?.click()}
              className={maroon.ghost}
              disabled={busy}
            >
              📎 Add file
            </button>
          </div>
        </Card>

        {err ? (
          <p className="rounded-md bg-red-50 p-2 text-sm text-red-900">{err}</p>
        ) : null}

        <Card className="flex flex-col gap-3">
          <h3 className="font-semibold">
            {myTurn ? "Your decision" : "Comment"}
          </h3>
          <textarea
            rows={3}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            className={maroon.field}
            placeholder={
              myTurn
                ? "Note (required to reject)"
                : "Add a comment for the sender and approvers"
            }
          />
          <div className="flex flex-wrap gap-2">
            {myTurn ? (
              <>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() =>
                    void run(() => decide(doc.id, "approve", note))
                  }
                  className={maroon.btn}
                >
                  Approve
                </button>
                <button
                  type="button"
                  disabled={busy || !note.trim()}
                  onClick={() => void run(() => decide(doc.id, "reject", note))}
                  className="rounded-md border border-red-700 px-4 py-2 font-medium text-red-700 disabled:opacity-50"
                >
                  Reject
                </button>
              </>
            ) : null}
            <button
              type="button"
              disabled={busy || !note.trim()}
              onClick={() => void run(() => decide(doc.id, "comment", note))}
              className={maroon.ghost}
            >
              Comment
            </button>
            {(mine || user?.roles.includes("admin")) &&
            doc.status === "in_review" ? (
              <button
                type="button"
                disabled={busy}
                onClick={() => void run(() => withdraw(doc.id, note))}
                className={`${maroon.ghost} ml-auto`}
              >
                Withdraw
              </button>
            ) : null}
          </div>
        </Card>

        <Card>
          <h3 className="mb-3 font-semibold">History</h3>
          <ol className="flex flex-col gap-3 text-sm">
            <li>
              <b>{doc.createdName}</b> sent it ·{" "}
              {plantTime(doc.createdAt, {
                month: "short",
                day: "numeric",
                hour: "numeric",
                minute: "2-digit",
              })}
            </li>
            {doc.decisions.map((x, i) => (
              <li key={i}>
                <b>{x.byName || "System"}</b> {VERB[x.decision] ?? x.decision}
                {x.decision === "escalated" ? ` ${x.note}` : ""} at{" "}
                {stepLabel(doc, x.step)} ·{" "}
                {plantTime(x.at, {
                  month: "short",
                  day: "numeric",
                  hour: "numeric",
                  minute: "2-digit",
                })}
                {x.note && x.decision !== "escalated" ? (
                  <p className="mt-1 whitespace-pre-wrap rounded-md bg-[#F7ECEE] p-2 dark:bg-[#3a1f24]">
                    {x.note}
                  </p>
                ) : null}
              </li>
            ))}
          </ol>
        </Card>
      </div>

      <Card className="self-start">
        <h3 className="mb-3 font-semibold">Route</h3>
        <ol className="flex flex-col gap-3 text-sm">
          {doc.steps.map((s, i) => (
            <li key={i} className="flex gap-3">
              <span
                className={`flex size-6 shrink-0 items-center justify-center rounded-full text-xs font-bold ${
                  steps[i] === "done"
                    ? "bg-[#7A1F2B] text-white"
                    : steps[i] === "current"
                      ? "bg-amber-400 text-black"
                      : steps[i] === "stopped"
                        ? "bg-red-600 text-white"
                        : "bg-[#E6C9CE] text-[#7A1F2B]"
                }`}
              >
                {steps[i] === "done" ? "✓" : i + 1}
              </span>
              <div>
                <p className="font-medium">{s.label || `Step ${i + 1}`}</p>
                <p className="text-muted-foreground">
                  {s.mode === "all" ? "All of: " : "Any one of: "}
                  {s.approvers.map((a) => targetLabel(a)).join(", ")}
                </p>
                {steps[i] === "current" ? (
                  <p className="text-amber-800 dark:text-amber-300">
                    Waiting on {doc.waiting.map(who).join(", ")}
                  </p>
                ) : null}
              </div>
            </li>
          ))}
        </ol>
      </Card>
    </div>
  );
}
