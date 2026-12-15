"use client";

import { useEffect, useRef, useState } from "react";
import { reasonReady } from "@/lib/kiosk/board";
import { FilePicker } from "@/components/files/file-picker";

export type RaiseQueue = {
  id: string;
  name: string;
  reasons: string[];
  reasonRequired: boolean;
};

/**
 * Reason, optional note, then the call.
 * Photos/files are chosen here and uploaded right after the request is made.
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
  onSubmit: (input: { reason: string; note: string; files: File[] }) => void;
  onClose: () => void;
}) {
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [files, setFiles] = useState<File[]>([]);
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
    const next = { reason: reason.trim(), note: note.trim(), files };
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
    <div className="kiosk-sheet">
      <div className="kiosk-header">
        <h2 className="text-4xl">{queue.name}</h2>
        <button type="button" onClick={onClose} className="kiosk-secondary">
          Close
        </button>
      </div>

      {shownError ? (
        <p role="alert" className="alert-bad text-2xl font-semibold">
          {shownError}
        </p>
      ) : null}

      {step === "confirm" ? (
        <div className="flex flex-1 flex-col gap-6 p-6">
          <p className="text-3xl font-bold text-navy">Call {queue.name}?</p>
          <p className="text-2xl">
            Reason: {reason.trim() === "" ? "None" : reason.trim()}
          </p>
          {note.trim() !== "" ? (
            <p className="text-2xl">Note: {note.trim()}</p>
          ) : null}
          <div className="mt-auto grid grid-cols-2 gap-4">
            <button
              type="button"
              onClick={() => setStep("edit")}
              className="kiosk-secondary text-2xl"
            >
              Back
            </button>
            <button
              type="button"
              onClick={submit}
              disabled={pending}
              className="kiosk-primary text-3xl"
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
                      className="kiosk-chip text-2xl"
                    >
                      {item}
                    </button>
                  );
                })}
              </div>
            </div>
          ) : null}

          <label className="flex flex-col gap-2 text-xl font-semibold text-navy">
            Reason{queue.reasonRequired ? "" : " (optional)"}
            <input
              value={reason}
              onChange={(event) => {
                setReason(event.target.value);
                setLocalError(null);
              }}
              className="kiosk-field"
            />
          </label>

          <label className="flex flex-col gap-2 text-xl font-semibold text-navy">
            Note (optional)
            <textarea
              value={note}
              onChange={(event) => setNote(event.target.value)}
              rows={3}
              className="kiosk-field"
            />
          </label>

          <FilePicker files={files} onChange={setFiles} big />

          <button
            type="submit"
            disabled={pending}
            className="kiosk-primary mt-auto text-3xl"
          >
            {pending
              ? "Calling…"
              : requireConfirm
                ? "Review call"
                : `Call ${queue.name}`}
          </button>
        </form>
      )}
    </div>
  );
}
