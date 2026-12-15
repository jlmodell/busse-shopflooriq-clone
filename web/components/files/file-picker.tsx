"use client";

import { useRef } from "react";
import { ACCEPT, MAX_FILE_BYTES, prettySize } from "@/lib/files/files";

/**
 * Chooses photos/files before a request is sent. On tablets and phones the
 * system sheet offers the camera; on PCs it's the file browser.
 */
export function FilePicker({
  files,
  onChange,
  big = false,
}: {
  files: File[];
  onChange: (files: File[]) => void;
  big?: boolean;
}) {
  const input = useRef<HTMLInputElement>(null);
  const tooBig = files.filter((f) => f.size > MAX_FILE_BYTES);
  return (
    <div className="flex flex-col gap-2">
      <input
        ref={input}
        type="file"
        multiple
        accept={ACCEPT}
        className="hidden"
        onChange={(e) => {
          const picked = Array.from(e.target.files ?? []);
          onChange([...files, ...picked].slice(0, 20));
          e.target.value = "";
        }}
      />
      <button
        type="button"
        onClick={() => input.current?.click()}
        className={
          big
            ? "kiosk-secondary self-start text-2xl"
            : "self-start rounded-md border px-3 py-1.5 text-sm"
        }
      >
        📎 Add photo or file
      </button>
      {files.length > 0 ? (
        <ul
          className={
            big
              ? "flex flex-wrap gap-2 text-xl"
              : "flex flex-wrap gap-2 text-sm"
          }
        >
          {files.map((f, i) => (
            <li
              key={i}
              className="flex items-center gap-2 rounded-full border px-3 py-1"
            >
              <span className="max-w-[16rem] truncate">{f.name}</span>
              <span className="text-muted-foreground">
                {prettySize(f.size)}
              </span>
              <button
                type="button"
                aria-label={`Remove ${f.name}`}
                onClick={() => onChange(files.filter((_, j) => j !== i))}
              >
                ✕
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      {tooBig.length > 0 ? (
        <p className="text-red-700">
          Too big (15 MB max): {tooBig.map((f) => f.name).join(", ")}
        </p>
      ) : null}
    </div>
  );
}
