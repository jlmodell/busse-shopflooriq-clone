// @vitest-environment jsdom

import { createElement } from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { RaiseTicket, type RaiseQueue } from "./raise-ticket";

const parts: RaiseQueue = {
  id: "parts",
  name: "Parts",
  reasons: ["Missing piece", "Damaged"],
  reasonRequired: true,
};

afterEach(() => {
  cleanup();
});

function renderRaise(
  over: Partial<{
    queue: RaiseQueue;
    requireConfirm: boolean;
    pending: boolean;
    error: string | null;
  }> = {},
) {
  const onSubmit = vi.fn();
  const onClose = vi.fn();
  render(
    createElement(RaiseTicket, {
      queue: over.queue ?? parts,
      requireConfirm: over.requireConfirm ?? false,
      pending: over.pending ?? false,
      error: over.error ?? null,
      onSubmit,
      onClose,
    }),
  );
  return { onSubmit, onClose };
}

test("a required reason blocks the call", () => {
  const { onSubmit } = renderRaise();
  fireEvent.click(screen.getByRole("button", { name: "Call Parts" }));
  expect(screen.getByRole("alert").textContent).toBe("A reason is required.");
  expect(onSubmit).not.toHaveBeenCalled();
});

test("a quick pick fills the reason and submits once", () => {
  const { onSubmit } = renderRaise();
  fireEvent.click(screen.getByRole("button", { name: "Missing piece" }));
  expect(
    screen
      .getByRole("button", { name: "Missing piece" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  const call = screen.getByRole("button", { name: "Call Parts" });
  fireEvent.click(call);
  fireEvent.click(call);
  expect(onSubmit).toHaveBeenCalledTimes(1);
  expect(onSubmit).toHaveBeenCalledWith({
    reason: "Missing piece",
    note: "",
    files: [],
  });
});

test("requireConfirm shows the reason before the call", () => {
  const { onSubmit } = renderRaise({ requireConfirm: true });
  fireEvent.change(screen.getByLabelText("Reason"), {
    target: { value: "Wrong fixture" },
  });
  fireEvent.change(screen.getByLabelText("Note (optional)"), {
    target: { value: "bay 2" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Review call" }));
  expect(onSubmit).not.toHaveBeenCalled();
  expect(screen.getByText("Call Parts?")).toBeTruthy();
  expect(screen.getByText("Reason: Wrong fixture")).toBeTruthy();
  expect(screen.getByText("Note: bay 2")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Call now" }));
  expect(onSubmit).toHaveBeenCalledWith({
    reason: "Wrong fixture",
    note: "bay 2",
    files: [],
  });
});

test("a pending call ignores another tap", () => {
  const { onSubmit } = renderRaise({
    queue: { ...parts, reasonRequired: false },
    pending: true,
  });
  const calling = screen.getByRole("button", { name: "Calling…" });
  const form = calling.closest("form");
  if (!form) {
    throw new Error("call form missing");
  }
  fireEvent.submit(form);
  expect(onSubmit).not.toHaveBeenCalled();
});

test("shows a server 409 on the sheet", () => {
  renderRaise({ error: "409: an open ticket already exists" });
  expect(screen.getByRole("alert").textContent).toBe(
    "409: an open ticket already exists",
  );
});
