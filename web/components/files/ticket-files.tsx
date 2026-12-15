"use client";

import { useRef, useState } from "react";
import type { Ticket } from "@/lib/api/types";
import {
  ACCEPT,
  fileUrl,
  isImage,
  prettySize,
  uploadFile,
  type FileRef,
} from "@/lib/files/files";

/**
 * Photos and documents on a request: thumbnails open full size in a new tab,
 * documents download. "Add" uploads straight away; the live feed refreshes
 * every screen, and onUpdated lets the caller update sooner.
 */
export function TicketFiles({
  ticket,
  big = false,
  canAdd = true,
  onUpdated,
}: {
  ticket: Ticket & { files?: FileRef[] };
  big?: boolean;
  canAdd?: boolean;
  onUpdated?: (t: Ticket) => void;
}) {
  const files = ticket.files ?? [];
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const thumb = big ? "size-24" : "size-16";

  async function add(list: File[]) {
    setBusy(true);
    setErr(null);
    try {
      for (const f of list) onUpdated?.(await uploadFile(ticket.id, f));
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  }

  if (files.length === 0 && !canAdd) return null;
  return (
    <div className="mt-2 flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        {files.map((f) =>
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
                loading="lazy"
                className={`${thumb} rounded-md border object-cover`}
              />
            </a>
          ) : (
            <a
              key={f.id}
              href={fileUrl(f.id)}
              target="_blank"
              rel="noreferrer"
              className={`flex items-center gap-1 rounded-md border px-2 py-1 ${big ? "text-xl" : "text-sm"} underline-offset-2 hover:underline`}
            >
              📄 <span className="max-w-[12rem] truncate">{f.name}</span>
              <span className="text-muted-foreground">
                {prettySize(f.size)}
              </span>
            </a>
          ),
        )}
        {canAdd ? (
          <>
            <input
              ref={input}
              type="file"
              multiple
              accept={ACCEPT}
              className="hidden"
              onChange={(e) => {
                const list = Array.from(e.target.files ?? []);
                e.target.value = "";
                if (list.length) void add(list);
              }}
            />
            <button
              type="button"
              disabled={busy}
              onClick={() => input.current?.click()}
              className={
                big
                  ? "kiosk-secondary text-xl"
                  : "rounded-md border px-2 py-1 text-sm"
              }
            >
              {busy ? "Uploading…" : "📎 Add"}
            </button>
          </>
        ) : null}
      </div>
      {err ? (
        <p className={big ? "text-xl text-red-700" : "text-sm text-red-700"}>
          {err}
        </p>
      ) : null}
    </div>
  );
}
