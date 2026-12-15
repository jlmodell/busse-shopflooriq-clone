"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage, requestCode } from "@/lib/api/client";
import { normalizeEmail } from "@/lib/auth/email";
import { saveLoginEmail } from "@/lib/login-email";

const fieldClass = "h-12 px-3 text-base md:text-base";

export function LoginEmailForm() {
  useEffect(() => {
    const n = new URLSearchParams(window.location.search).get("next");
    try {
      if (n) sessionStorage.setItem("sfiq_next", n);
    } catch {}
  }, []);
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [mailDown, setMailDown] = useState(false);
  const [pending, setPending] = useState(false);

  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const normalized = normalizeEmail(email);
    if (!normalized.ok) {
      setError(normalized.message);
      return;
    }
    setPending(true);
    setError(null);
    try {
      await requestCode(normalized.email);
      saveLoginEmail(normalized.email);
      router.push("/login/code");
    } catch (err) {
      // Email outage (503 email_unavailable): the code still exists; IT or an
      // admin can read it out. Keep the email and offer the code screen.
      if (err instanceof ApiError && err.code === "email_unavailable") {
        saveLoginEmail(normalized.email);
        setMailDown(true);
      }
      setError(errorMessage(err, "Could not send a code."));
      setPending(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-4">
      <div className="flex flex-col gap-2">
        <Label htmlFor="email">Email</Label>
        <Input
          id="email"
          name="email"
          type="email"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          required
          value={email}
          disabled={pending}
          onChange={(event) => setEmail(event.target.value)}
          className={fieldClass}
        />
      </div>
      {error ? (
        <p role="alert" className="alert-bad text-base font-semibold">
          {error}
          {mailDown ? (
            <>
              {" "}
              <a className="underline" href="/login/code">
                I have a code
              </a>
            </>
          ) : null}
        </p>
      ) : null}
      <Button type="submit" className="h-12 text-base" disabled={pending}>
        {pending ? "Sending…" : "Send code"}
      </Button>
    </form>
  );
}
