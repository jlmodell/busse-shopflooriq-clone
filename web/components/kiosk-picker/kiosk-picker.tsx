"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { BusseLogo } from "@/components/busse-logo";
import { KioskScreen } from "@/components/kiosk/kiosk-screen";
import { errorMessage, listLines, listStations, me } from "@/lib/api/client";
import type { Line, Station } from "@/lib/api/types";

type State =
  | { kind: "loading" }
  | { kind: "kiosk" } // pairing link, paired PC, or signed out: KioskScreen handles it
  | { kind: "pick"; stations: Station[]; lines: Line[] }
  | { kind: "error"; message: string };

/**
 * /kiosk: paired station PCs are sent to /kiosk/<their station>; signed-in
 * people get a station picker grouped by line; everyone else sees the
 * pairing screen.
 */
export function KioskPicker() {
  const router = useRouter();
  const params = useSearchParams();
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    if (params.get("pair")) {
      setState({ kind: "kiosk" });
      return;
    }
    let cancelled = false;
    me()
      .then(async (session) => {
        if (session.stationId) {
          router.replace(`/kiosk/${encodeURIComponent(session.stationId)}`);
          return;
        }
        if (!session.user) {
          if (!cancelled) setState({ kind: "kiosk" });
          return;
        }
        const [stations, lines] = await Promise.all([
          listStations(),
          listLines().catch(() => [] as Line[]),
        ]);
        if (!cancelled) setState({ kind: "pick", stations, lines });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        // 401 = signed out: show the normal "not paired" screen
        if (
          err instanceof Error &&
          "status" in err &&
          (err as { status: number }).status === 401
        ) {
          setState({ kind: "kiosk" });
          return;
        }
        setState({
          kind: "error",
          message: errorMessage(err, "Could not load stations."),
        });
      });
    return () => {
      cancelled = true;
    };
  }, [params, router]);

  if (state.kind === "kiosk") return <KioskScreen />;
  if (state.kind === "loading")
    return <p className="kiosk-shell px-6 py-8 text-4xl text-navy">Loading…</p>;
  if (state.kind === "error") {
    return (
      <div className="kiosk-shell px-6 py-8">
        <p role="alert" className="alert-bad text-2xl font-semibold">
          {state.message}
        </p>
      </div>
    );
  }

  const byOrder = (a: Station, b: Station) =>
    a.order - b.order || a.name.localeCompare(b.name);
  const groups = [...state.lines]
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0))
    .map((line) => ({
      name: line.name,
      stations: state.stations
        .filter((s) => s.lineId === line.id)
        .sort(byOrder),
    }))
    .filter((g) => g.stations.length > 0);
  const loose = state.stations
    .filter((s) => !state.lines.some((l) => l.id === s.lineId))
    .sort(byOrder);
  if (loose.length) groups.push({ name: "Other stations", stations: loose });

  return (
    <div className="kiosk-shell px-6 py-8">
      <div className="mb-6 flex items-center gap-4">
        <BusseLogo href="/" />
        <Link href="/" className="kiosk-secondary ml-auto">
          Home
        </Link>
      </div>
      <h1 className="text-5xl">Open a station screen</h1>
      <p className="mt-2 text-2xl text-ink-muted">
        Each station has its own address — bookmark it on that location&apos;s
        PC. A PC paired from Admin opens its station automatically.
      </p>
      <div className="mt-6 flex flex-col gap-6">
        {groups.map((g) => (
          <section key={g.name} aria-label={g.name}>
            <h2 className="text-3xl">{g.name}</h2>
            <ul className="mt-3 flex flex-wrap gap-3">
              {g.stations.map((s) => (
                <li key={s.id}>
                  <Link
                    className="kiosk-chip inline-block text-2xl"
                    href={`/kiosk/${encodeURIComponent(s.id)}`}
                  >
                    {s.name}
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </div>
  );
}
