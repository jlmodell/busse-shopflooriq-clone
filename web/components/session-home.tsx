"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { SiteChrome } from "@/components/site-chrome";
import { Button } from "@/components/ui/button";
import { ApiError, errorMessage, logout, me } from "@/lib/api/client";
import type { Me } from "@/lib/api/types";

export function SessionHome() {
  const router = useRouter();
  const [session, setSession] = useState<Me | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);
  const [pending, setPending] = useState(false);

  useEffect(() => {
    let cancelled = false;
    me()
      .then((next) => {
        if (!cancelled) {
          setSession(next);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  async function onLogout() {
    setPending(true);
    setError(null);
    try {
      await logout();
      router.push("/login");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        router.push("/login");
        return;
      }
      setError(err);
      setPending(false);
    }
  }

  const signedOut = error instanceof ApiError && error.status === 401;

  return (
    <SiteChrome current="/">
      <div className="page flex flex-col gap-6">
        <div>
          <p className="eyebrow">Session</p>
          <h1>Shop floor</h1>
          <p className="lede">This is the signed-in session from GET /me.</p>
        </div>

        {loading ? <p className="note">Loading session…</p> : null}

        {signedOut ? (
          <div className="flex flex-col items-start gap-3">
            <p>Not signed in.</p>
            <Button asChild className="h-12 text-base">
              <Link href="/login">Sign in</Link>
            </Button>
          </div>
        ) : null}

        {!loading && error && !signedOut ? (
          <p role="alert" className="alert-bad font-semibold">
            {errorMessage(error, "Could not load the session.")}
          </p>
        ) : null}

        {session?.user ? (
          <dl className="session-card grid gap-3">
            <Field label="Name" value={session.user.name || "—"} />
            <Field label="Email" value={session.user.email} />
            <Field label="Id" value={session.user.id} />
            <Field
              label="Roles"
              value={session.user.roles.join(", ") || "none"}
            />
            <Field
              label="Queues"
              value={session.user.queueIds.join(", ") || "none"}
            />
            <Field label="Active" value={session.user.active ? "yes" : "no"} />
          </dl>
        ) : null}

        {session?.stationId ? (
          <p>Kiosk session for station {session.stationId}.</p>
        ) : null}

        {session ? (
          <Button
            type="button"
            variant="outline"
            className="h-12 w-fit text-base"
            disabled={pending}
            onClick={onLogout}
          >
            {pending ? "Signing out…" : "Log out"}
          </Button>
        ) : null}
      </div>
    </SiteChrome>
  );
}

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div className="grid grid-cols-[7rem_1fr] gap-2">
      <dt className="text-ink-muted">{label}</dt>
      <dd>{value}</dd>
    </div>
  );
}
