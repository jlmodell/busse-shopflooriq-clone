import { afterEach, expect, test, vi } from "vitest";
import { fileUrl, isImage, prettySize, uploadFile } from "./files";

afterEach(() => vi.unstubAllGlobals());

test("helpers", () => {
  expect(fileUrl("a b")).toBe("/api/v1/files/a%20b");
  expect(isImage({ type: "image/png" })).toBe(true);
  expect(isImage({ type: "image/heic" })).toBe(false);
  expect(isImage({ type: "application/pdf" })).toBe(false);
  expect(prettySize(500)).toBe("500 B");
  expect(prettySize(2048)).toBe("2 KB");
  expect(prettySize(3 * 1024 * 1024)).toBe("3.0 MB");
});

test("uploadFile posts multipart and maps errors", async () => {
  const fetchMock = vi
    .fn()
    .mockResolvedValueOnce(
      new Response(JSON.stringify({ id: "t1" }), { status: 201 }),
    );
  vi.stubGlobal("fetch", fetchMock);
  const t = await uploadFile(
    "t1",
    new File(["x"], "a.txt", { type: "text/plain" }),
  );
  expect(t.id).toBe("t1");
  expect(fetchMock.mock.calls[0][0]).toBe("/api/v1/tickets/t1/files");
  expect(fetchMock.mock.calls[0][1].body).toBeInstanceOf(FormData);

  fetchMock.mockResolvedValueOnce(
    new Response(JSON.stringify({ error: "file_type", message: "x" }), {
      status: 415,
    }),
  );
  await expect(
    uploadFile("t1", new File(["x"], "a.svg")),
  ).rejects.toMatchObject({ code: "file_type" });

  await expect(
    uploadFile("t1", new File([new Uint8Array(16 * 1024 * 1024)], "big.bin")),
  ).rejects.toMatchObject({
    code: "file_too_big",
  });
});
