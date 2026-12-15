const KEY = "sfiq_login_email";

export function saveLoginEmail(email: string): void {
  sessionStorage.setItem(KEY, email);
}

export function readLoginEmail(): string | null {
  return sessionStorage.getItem(KEY);
}

export function clearLoginEmail(): void {
  sessionStorage.removeItem(KEY);
}
