/** Client-side check aligned with server/internal/auth.NormalizeEmail. */

export const ALLOWED_EMAIL_DOMAIN = "busseinc.com";

const PLAIN_EMAIL = /^[^\s@]+@[^\s@]+$/;

export type EmailErrorCode = "bad_email" | "domain";

export type NormalizedEmail =
  | { ok: true; email: string }
  | { ok: false; code: EmailErrorCode; message: string };

/**
 * Trim, accept an optional `Name <addr>` wrapper (net/mail.ParseAddress does),
 * lower-case, and require `@domain`.
 */
export function normalizeEmail(
  raw: string,
  domain: string = ALLOWED_EMAIL_DOMAIN,
): NormalizedEmail {
  const trimmed = raw.trim();
  const wrapped = trimmed.match(/^.*<([^<>]+)>$/);
  const address = (wrapped ? wrapped[1] : trimmed).trim().toLowerCase();
  if (address === "" || !PLAIN_EMAIL.test(address)) {
    return {
      ok: false,
      code: "bad_email",
      message: "Enter a valid email address.",
    };
  }
  const suffix = "@" + domain.trim().toLowerCase();
  if (!address.endsWith(suffix)) {
    return {
      ok: false,
      code: "domain",
      message: `Only @${domain.trim().toLowerCase()} addresses can sign in.`,
    };
  }
  return { ok: true, email: address };
}

/** Six digits, after trim. Leading zeros count. */
export function isSixDigitCode(raw: string): boolean {
  return /^\d{6}$/.test(raw.trim());
}
