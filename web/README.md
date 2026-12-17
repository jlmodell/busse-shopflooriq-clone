# Shop Floor web

Next.js 15 (App Router, TypeScript), Tailwind CSS, and shadcn/ui. Requires Node 22.

The browser talks only to this app. `next.config.mjs` rewrites `/api/v1/*` to the Go server (`SFIQ_SERVER_URL`, default `http://127.0.0.1:8080`). Sign-in uses the httpOnly cookie `sfiq_session` (`credentials: "include"`). Page script never reads that cookie.

## Setup

```bash
cd web
cp .env.example .env
npm install
npm run dev
```

Visual rules are in [`docs/STYLE.md`](../docs/STYLE.md) (Outfit, Fraunces, navy and teal). Open `/login`, enter an `@busseinc.com` email, then the 6-digit code. The home page shows `GET /me`. `/kiosk` is the station tablet: it redeems `?pair=`, lists that station's queues, and follows open tickets on `GET /stream`. That stream is proxied by `app/api/v1/stream` so events are not buffered. `/board`, `/tv`, and `/admin` are placeholders.

## Checks

```bash
npm run lint
npm run typecheck
npm test
npm run build
```
