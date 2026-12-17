"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { errorMessage, requestCode, verifyCode } from "@/lib/api/client";
import { isSixDigitCode } from "@/lib/auth/email";
import { clearLoginEmail, readLoginEmail } from "@/lib/login-email";

const fieldClass =
  "h-12 px-3 text-center text-2xl tracking-[0.4em] tabular-nums md:text-2xl";

export function LoginCodeForm() {
  const router = useRouter();
  const loaded = useRef(false);
  const [email, setEmail] = useState<string | null>(null);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [pending, setPending] = useState(false);

  useEffect(() => {
    if (loaded.current) {
      return;
    }
    loaded.current = true;
    const stored = readLoginEmail();
    if (!stored) {
      router.replace("/login");
      return;
    }
    setEmail(stored);
  }, [router]);

  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!email) {
      return;
    }
    if (!isSixDigitCode(code)) {
      setError("Enter the 6-digit code.");
      return;
    }
    setPending(true);
    setError(null);
    try {
      await verifyCode(email, code.trim());
      clearLoginEmail();
      router.push(takeNext());
    } catch (err) {
      setError(errorMessage(err, "That code did not work."));
      setPending(false);
    }
  }

  async function onResend() {
    if (!email) {
      return;
    }
    setPending(true);
    setError(null);
    setNotice(null);
    try {
      await requestCode(email);
      setNotice("If that address can sign in, a new code is on its way.");
    } catch (err) {
      setError(errorMessage(err, "Could not send a code."));
    } finally {
      setPending(false);
    }
  }

  function onDifferentEmail() {
    clearLoginEmail();
    router.push("/login");
  }

  if (!email) {
    return (
      <p className="text-sm text-muted-foreground">
        Checking the sign-in email…
      </p>
    );
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <Label htmlFor="code">Code for {email}</Label>
        <Input
          id="code"
          name="code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9]{6}"
          maxLength={6}
          required
          value={code}
          disabled={pending}
          onChange={(event) => setCode(event.target.value)}
          className={fieldClass}
        />
      </div>
      {error ? (
        <p role="alert" className="alert-bad text-base font-semibold">
          {error}
        </p>
      ) : null}
      {notice ? (
        <p className="text-sm text-muted-foreground">{notice}</p>
      ) : null}
      <Button type="submit" className="h-12 text-base" disabled={pending}>
        {pending ? "Checking…" : "Sign in"}
      </Button>
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          className="h-10"
          disabled={pending}
          onClick={onResend}
        >
          Send another code
        </Button>
        <Button
          type="button"
          variant="ghost"
          className="h-10"
          disabled={pending}
          onClick={onDifferentEmail}
        >
          Use a different email
        </Button>
      </div>
    </form>
  );
}

/** Where to go after sign-in: a same-site path saved by the login page. */
function takeNext(): string {
  try {
    const n = sessionStorage.getItem("sfiq_next");
    sessionStorage.removeItem("sfiq_next");
    // same-site paths only: no "//host" or "/\\host" (browsers treat \\ as /)
    if (n && /^\/[A-Za-z0-9]/.test(n) && !n.includes("\\")) return n;
  } catch {}
  return "/";
}
