"use client";

import { useEffect, useRef, useState } from "react";
import { reasonReady } from "@/lib/kiosk/board";

export type RaiseQueue = {
  id: string;
  name: string;
  reasons: string[];
  reasonRequired: boolean;
};

/**
 * Reason, optional note, then the call.
 * TODO(photo): no upload until POST /tickets accepts an attachment.
 * NewTicket is {stationId, queueId, reason, note} only.
 */
export function RaiseTicket({
  queue,
  requireConfirm,
  pending,
  error,
  onSubmit,
  onClose,
}: {
  queue: RaiseQueue;
  requireConfirm: boolean;
  pending: boolean;
  error: string | null;
  onSubmit: (input: { reason: string; note: string }) => void;
  onClose: () => void;
}) {
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [step, setStep] = useState<"edit" | "confirm">("edit");
  const [localError, setLocalError] = useState<string | null>(null);
  const lock = useRef(false);

  useEffect(() => {
    if (!pending) {
      lock.current = false;
    }
  }, [pending]);

  function submit() {
    if (lock.current || pending) {
      return;
    }
    const next = { reason: reason.trim(), note: note.trim() };
    if (!reasonReady(queue.reasonRequired, next.reason)) {
      setLocalError("A reason is required.");
      return;
    }
    if (requireConfirm && step === "edit") {
      setLocalError(null);
      setStep("confirm");
      return;
    }
    lock.current = true;
    setLocalError(null);
    onSubmit(next);
  }

  const shownError = error ?? localError;

  return (
    <div className="fixed inset-0 z-20 flex flex-col bg-black text-white">
      <div className="flex items-center justify-between gap-4 border-b-4 border-white px-6 py-4">
        <h2 className="text-4xl font-bold">{queue.name}</h2>
        <button
          type="button"
          onClick={onClose}
          className="min-h-16 rounded-xl border-4 border-white px-6 text-2xl font-bold"
        >
          Close
        </button>
      </div>

      {shownError ? (
        <p role="alert" className="bg-red-600 px-6 py-4 text-2xl font-semibold">
          {shownError}
        </p>
      ) : null}

      {step === "confirm" ? (
        <div className="flex flex-1 flex-col gap-6 p-6">
          <p className="text-3xl font-bold">Call {queue.name}?</p>
          <p className="text-2xl">
            Reason: {reason.trim() === "" ? "None" : reason.trim()}
          </p>
          {note.trim() !== "" ? <p className="text-2xl">Note: {note.trim()}</p> : null}
          <div className="mt-auto grid grid-cols-2 gap-4">
            <button
              type="button"
              onClick={() => setStep("edit")}
              className="min-h-20 rounded-xl border-4 border-white text-2xl font-bold"
            >
              Back
            </button>
            <button
              type="button"
              onClick={submit}
              disabled={pending}
              className="min-h-20 rounded-xl bg-amber-400 text-3xl font-bold text-black disabled:opacity-50"
            >
              {pending ? "Calling…" : "Call now"}
            </button>
          </div>
        </div>
      ) : (
        <form
          className="flex flex-1 flex-col gap-5 p-6"
          onSubmit={(event) => {
            event.preventDefault();
            submit();
          }}
        >
          {queue.reasons.length > 0 ? (
            <div className="flex flex-col gap-3">
              <p className="text-xl font-semibold">Quick picks</p>
              <div className="grid grid-cols-2 gap-3">
                {queue.reasons.map((item) => {
                  const selected = reason === item;
                  return (
                    <button
                      key={item}
                      type="button"
                      aria-pressed={selected}
                      onClick={() => {
                        setReason(item);
                        setLocalError(null);
                      }}
                      className={
                        selected
                          ? "min-h-16 rounded-xl border-4 border-amber-400 bg-white px-4 text-2xl font-bold text-black"
                          : "min-h-16 rounded-xl border-4 border-white px-4 text-2xl font-bold"
                      }
                    >
                      {item}
                    </button>
                  );
                })}
              </div>
            </div>
          ) : null}

          <label className="flex flex-col gap-2 text-xl font-semibold">
            Reason{queue.reasonRequired ? "" : " (optional)"}
            <input
              value={reason}
              onChange={(event) => {
                setReason(event.target.value);
                setLocalError(null);
              }}
              className="min-h-16 rounded-xl border-4 border-white bg-black px-4 text-2xl text-white"
            />
          </label>

          <label className="flex flex-col gap-2 text-xl font-semibold">
            Note (optional)
            <textarea
              value={note}
              onChange={(event) => setNote(event.target.value)}
              rows={3}
              className="rounded-xl border-4 border-white bg-black px-4 py-3 text-2xl text-white"
            />
          </label>

          <button
            type="submit"
            disabled={pending}
            className="mt-auto min-h-20 rounded-xl bg-amber-400 text-3xl font-bold text-black disabled:opacity-50"
          >
            {pending ? "Calling…" : requireConfirm ? "Review call" : `Call ${queue.name}`}
          </button>
        </form>
      )}
    </div>
  );
}
