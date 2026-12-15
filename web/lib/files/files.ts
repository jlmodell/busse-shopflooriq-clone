import { API_BASE, ApiError } from "@/lib/api/client";
import type { Ticket } from "@/lib/api/types";

export type FileRef = {
  id: string;
  name: string;
  type: string;
  size: number;
  by: string;
  at: string;
};

export const MAX_FILE_BYTES = 15 * 1024 * 1024;
export const ACCEPT =
  "image/*,application/pdf,.pdf,.txt,.csv,.xlsx,.xls,.docx,.doc,text/plain,text/csv";

export function fileUrl(id: string): string {
  return `${API_BASE}/files/${encodeURIComponent(id)}`;
}

export function isImage(f: { type: string }): boolean {
  return (
    f.type.startsWith("image/") &&
    f.type !== "image/heic" &&
    f.type !== "image/heif"
  );
}

export function prettySize(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

/** Big phone photos are shrunk to 1920 px JPEG before upload (fast on shop Wi-Fi). */
export async function shrinkImage(file: File, max = 1920): Promise<File> {
  if (!/^image\/(jpeg|png|webp)$/.test(file.type) || file.size < 1_500_000)
    return file;
  try {
    const bmp = await createImageBitmap(file);
    const scale = Math.min(1, max / Math.max(bmp.width, bmp.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(bmp.width * scale);
    canvas.height = Math.round(bmp.height * scale);
    canvas.getContext("2d")?.drawImage(bmp, 0, 0, canvas.width, canvas.height);
    const blob = await new Promise<Blob | null>((r) =>
      canvas.toBlob(r, "image/jpeg", 0.85),
    );
    if (!blob || blob.size >= file.size) return file;
    return new File([blob], file.name.replace(/\.\w+$/, "") + ".jpg", {
      type: "image/jpeg",
    });
  } catch {
    return file;
  }
}

const messages: Record<string, string> = {
  file_too_big: "That file is too big (15 MB max).",
  file_type:
    "That kind of file isn't allowed. Use a photo, PDF, Excel, Word or text file.",
  too_many_files: "This request already has 20 files.",
};

/** POST /tickets/:id/files — one file per call; returns the updated ticket. */
export async function uploadFile(
  ticketId: string,
  file: File,
): Promise<Ticket> {
  if (file.size > MAX_FILE_BYTES)
    throw new ApiError(413, "file_too_big", messages.file_too_big);
  const small = await shrinkImage(file);
  const form = new FormData();
  form.append("file", small, small.name);
  const r = await fetch(
    `${API_BASE}/tickets/${encodeURIComponent(ticketId)}/files`,
    {
      method: "POST",
      body: form,
      credentials: "include",
    },
  ).catch(() => {
    throw new ApiError(0, "network", "Couldn't reach the server.");
  });
  const body = await r.json().catch(() => ({}));
  if (r.status !== 201) {
    const code = typeof body.error === "string" ? body.error : "http_error";
    throw new ApiError(
      r.status,
      code,
      messages[code] ?? body.message ?? "Upload failed.",
    );
  }
  return body as Ticket;
}
