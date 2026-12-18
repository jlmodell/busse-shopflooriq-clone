"use client";

import { useEffect, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { API_BASE } from "@/lib/api/client";

declare global {
  interface Window {
    sfiqLink?: (token: string, name: string) => Promise<void>;
  }
}

/**
 * Opened inside the Windows desktop app. Issues a desktop token for the
 * signed-in person and hands it to the app (window.sfiqLink is bound by Go).
 */
export default function DesktopLinkPage() {
  const [msg, setMsg] = useState("Linking this PC for alerts…");
  useEffect(() => {
    (async () => {
      // "Sign in as someone else" from the tray: sign this window out first.
      if (new URLSearchParams(window.location.search).get("switch") === "1") {
        await fetch(`${API_BASE}/auth/logout`, { method: "POST" }).catch(() => undefined);
        window.location.href = "/login?next=/desktop/link";
        return;
      }
      const me = await fetch(`${API_BASE}/me`);
      if (me.status === 401) {
        window.location.href = "/login?next=/desktop/link";
        return;
      }
      const who = await me.json();
      if (!who.user) {
        setMsg(
          "This PC is signed in as a station. Sign in as yourself to get alerts.",
        );
        return;
      }
      if (!window.sfiqLink) {
        setMsg("Open this page from the Busse Shop Floor desktop app.");
        return;
      }
      const r = await fetch(`${API_BASE}/me/desktop-token`, { method: "POST" });
      if (!r.ok) {
        setMsg("Couldn't link this PC. Try again.");
        return;
      }
      const { token } = await r.json();
      await window.sfiqLink(token, who.user.name || who.user.email);
      setMsg(
        `Done — ${who.user.name || who.user.email} will get pop-up alerts on this PC.`,
      );
    })().catch(() => setMsg("Couldn't reach the server."));
  }, []);
  return (
    <main className="mx-auto flex min-h-svh max-w-md flex-col gap-5 px-5 py-8">
      <BusseLogo />
      <p className="text-xl">{msg}</p>
    </main>
  );
}
