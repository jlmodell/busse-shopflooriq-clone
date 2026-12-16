/** Admin sections (sidebar + overview cards). */
export const ADMIN_LINKS = [
  { href: "/admin", label: "Overview", blurb: "" },
  {
    href: "/admin/people",
    label: "People",
    blurb: "Emails, roles, managers, shifts, away",
  },
  {
    href: "/admin/groups",
    label: "Hunt groups",
    blurb: "Teams a ladder rung can call",
  },
  {
    href: "/admin/flows",
    label: "Request flows",
    blurb: "Buttons, ladders, escalation, lights",
  },
  {
    href: "/docs/routes",
    label: "Document routes",
    blurb: "Approval paths for routed documents (maroon tab)",
  },
  {
    href: "/admin/stations",
    label: "Stations & lines",
    blurb: "Stations, lines, station messages",
  },
  {
    href: "/admin/lights",
    label: "Andon lights",
    blurb: "Govee lights: status, test, setup",
  },
  {
    href: "/admin/timers",
    label: "Job timers",
    blurb: "Timer setup and lot history (search, averages, CSV)",
  },
  {
    href: "/admin/hours",
    label: "Shifts & breaks",
    blurb: "Working hours and break calendars",
  },
  {
    href: "/admin/access",
    label: "Sign-in & tablets",
    blurb: "Pair station PCs, sign-in codes when email is down",
  },
  {
    href: "/admin/test-alerts",
    label: "Test alerts",
    blurb: "Send a test email, pop-up or on-screen alert to anyone",
  },
  {
    href: "/admin/settings",
    label: "Plant settings",
    blurb: "Time zone everything runs on",
  },
] as const;
