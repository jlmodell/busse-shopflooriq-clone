# Busse house style

Visual language for Shop Floor. It comes from **busse-physical-inventory-v2**, which adapted it from **busse-pricing-v2**. Jeff wants this look. Do not restyle the app toward the old Shop Floor IQ UI (flat gray admin chrome, tiny type, square blue buttons).

Tokens and component rules below are the ones in that app's `app.css`, `base.html`, `login.html`, and `sheet.html`. The web app implements them in `web/app/globals.css` and `web/app/layout.tsx`. The logo is `web/public/busse-logo.png`.

## Color

Set `color-scheme` with the theme. Light is the default. Dark is `html[data-theme="dark"]` (the web app also sets the `dark` class so Tailwind and shadcn follow).

### Light

| Token | Hex | Use |
|---|---|---|
| `--navy` | `#0c3344` | Headings, nav text, label text |
| `--navy-deep` | `#071f2a` | Deepest navy. Shadows are tinted with it. Recovery banners |
| `--teal` | `#0aa3b8` | Brand accent, primary fill midpoint, links' underline bar |
| `--teal-deep` | `#077195` | Links, focus-adjacent borders, eyebrow text |
| `--teal-bright` | `#14a9bd` | Highlight stop in the primary gradient |
| `--teal-wash` | `#d9f4f7` | Selected chips, badges, active nav wash |
| `--cream` | `#f4f0e6` | Page background, utility bar, table header |
| `--sand` | `#e7e1d3` | Quiet fills, disabled floor controls |
| `--paper` | `#fffcf7` | Header surface, menus |
| `--card` | `#ffffff` | Cards, inputs' neighbor surfaces |
| `--control` | `#ffffff` | Input and select fill |
| `--ink` | `#14242c` | Body text |
| `--muted` | `#5b6c74` | Secondary text, placeholders, table header labels |
| `--line` | `#d4cec0` | Hairline borders, card and table rules |
| `--stroke` | `#857c74` | Input and button borders that must show on cream |
| `--hover` | `#faf7f1` | Secondary button hover |
| `--menu-hover` | `#e7f7fa` | Menu row hover |
| `--fill` | `#0aa3b8` | Primary button midpoint |
| `--fill-ink` | `#04242b` | Text on the teal fill and on teal-wash chips |
| `--page` | cream | Document background |
| `--top` | paper | Header background |
| `--nav` | navy | Reserved for a solid nav bar. This app uses a paper header with pill links |
| `--focus` | `#0c3344` | Focus ring |

### Dark

Same token names. Swap the values; do not invent a second palette.

| Token | Hex | Notes |
|---|---|---|
| `--navy` | `#d7eef3` | Headings flip to a light teal so they stay visible |
| `--navy-deep` | `#071f2a` | Unchanged |
| `--teal` | `#3ec3d2` | Brighter, for text and fills on navy |
| `--teal-deep` | `#8fd8e4` | Links |
| `--teal-wash` | `#145868` | Selected wash |
| `--cream` | `#0c3344` | Becomes a surface, not a page |
| `--sand` | `#164556` | Disabled and quiet fills |
| `--ink` | `#f4f0e6` | Body text |
| `--muted` | `#c5d4d8` | Secondary text. Lighter than the light theme so it clears the navy |
| `--line` | `#1e5162` | Borders |
| `--stroke` | `#6d8490` | Control borders |
| `--paper` | `#071f2a` | Page background in dark (`--page` points here) |
| `--card` | `#0c3344` | Cards |
| `--control` | `#12384a` | Inputs |
| `--fill` | `#14a9bd` | Primary fill |
| `--fill-ink` | `#04242b` | Stays dark. The teal button is still bright |
| `--focus` | `#8fd8e4` | Focus ring |
| `--top` | `#0c3344` | Header |
| `--page` | paper | |

### Status

These are row and banner colors, not a traffic-light chart. `--warn` is **text**, not a fill.

| Token | Light | Dark | Use |
|---|---|---|---|
| `--bad` | `#f4b6b6` | `#6e2424` | Error banners, failed rows |
| `--bad-ink` | `#1c1c1c` | `#ffe8e8` | Text on `--bad` |
| `--bad-line` | `#9d1c1c` | `#ff9a9a` | Outline on a bad row, missing-field ring |
| `--warn` | `#9d1c1c` | `#ffb4b4` | Warning **text** (lot missing, unsaved, over) |
| `--danger` | `#8f2d2d` | `#ffb4b4` | Destructive button label |
| `--ok` | `#e5f4ea` | `#1b4a30` | Healthy / accepted row fill |
| `--check` | `#f6e4b0` | `#3d3420` | Needs a look, not a failure |
| `--saved` | `#1f6b3a` | `#8fd4a8` | "Saved" text, with a check mark |
| `--zero` | `#5b6c74` | `#8a8a8a` | Empty or zero quantities |
| `--hint-flash` | `#ffe9a0` | `#6b5420` | One-shot highlight. Honor `prefers-reduced-motion` |

Shadows use `--shadow`: `rgba(7, 31, 42, 0.1)` in light, `rgba(0, 0, 0, 0.4)` in dark.

## Typography

| Role | Family | Weights | Fallback |
|---|---|---|---|
| Body, nav, labels, buttons, tables | Outfit | 400, 500, 600, 700 | Arial, then system sans |
| Headings (`h1`, `h2`, `.display`) | Fraunces | 500, 600, 700. Headings sit at **560** | Times New Roman, then Georgia |

The inventory app vendors the woff2 files and pins metric-matched fallbacks (`size-adjust`, `ascent-override`, `descent-override`) so the first paint does not jump. This repo loads both families with `next/font/google` (`display: swap`, `adjustFontFallback`), which generates the same kind of metric fallback. Do not commit woff2 files.

| Style | Size | Notes |
|---|---|---|
| Body | 16px | Line-height 1.45. Do not drop body text below 16px |
| `h1` | 2.4rem | Fraunces, weight 560, tracking `-0.03em`, line-height 1.08, color `--navy` |
| `h2` | 1.45rem | Same family. Margin above is the large step |
| `h3` | 1.05rem | Outfit, weight 600, color `--navy` |
| Eyebrow | 0.72rem | Outfit 600, uppercase, tracking `0.16em`, color `--teal-deep`. A 1.4rem teal bar sits before it |
| Lede | 16px | `--muted`, max-width about 40rem |
| Nav link | 0.84rem | Outfit 500 |
| Table header | 0.72rem | Outfit 600, uppercase, tracking `0.14em`, color `--muted` |
| Numbers in totals | 1.35rem | `font-variant-numeric: tabular-nums` |

Links are `--teal-deep` with an underline where they are inline. Nav links are not underlined.

## Space, radius, shadow

4px base. The inventory scale is `--s1` 4, `--s2` 8, `--s3` 12, `--s4` 16, `--s5` 24, `--s6` 32. That is Tailwind's 1, 2, 3, 4, 6, 8.

| Token | Value | Use |
|---|---|---|
| `--radius` | 10px | Inputs, error banners, small panels |
| `--card-radius` | 16px | Cards, modals, sheet panels |
| `--touch` | 40px | Minimum hit target for a finger |
| Pill | 999px | Nav links, primary and secondary buttons, badges, tags |

Page width is `min(1280px, calc(100% - 2rem))` for reading pages and `min(1440px, …)` for the header. Auth content is `min(28rem, …)` and starts about 8vh down.

Shadows stay small: cards are `0 1px 2px var(--shadow)`. Primary buttons add an inset top highlight and `0 8px 16px rgba(7, 31, 42, 0.12)`. Menus and modals use `0 12px 32px var(--shadow)`.

## Components

**Utility bar.** Cream strip, 1px `--line` bottom border, 0.78rem `--muted` text, 28px tall. Left: "Busse Hospital Disposables · Hauppauge, NY". Right: the product name.

**Header.** Paper background, bottom border `--line`. Logo is 44px tall (36px under 720px). In dark mode the logo sits on a white chip (`border-radius: 8px`, padding `2px 8px`) because the artwork is dark.

**Nav.** Horizontal pills. Outfit 500, min-height 36px, 1px `--line` border, cream-to-card gradient, slight inset highlight. Current page (`aria-current="page"`) uses a teal wash and `--fill-ink`. In dark mode the current pill keeps the wash and uses `--ink` so the label stays readable. Wrap or scroll; do not shrink the type to fit.

**Buttons.** Height 44px (48px on the auth card). Pill shape. Weight 600. Primary is a vertical gradient `#3ec3d2 → #0aa3b8 → #14a9bd`, border `--teal-deep`, text `--fill-ink`. Secondary is a card-to-cream gradient, border `--stroke`, text `--navy`. Danger is a card-to-blush gradient in light and a dark red gradient in dark, text `--danger`. Disabled is 45% opacity. Theme toggle and "sign out" are secondary pills at the 40px touch size.

**Inputs.** Height 44px (48px on auth, 36px inside a dense table). Radius 10px, border `--stroke`, fill `--control`, text `--ink`, placeholder `--muted`. Focus: border `--teal-deep` and a 2px `--focus` outline, 1px offset. The sign-in code field is centered, tabular, about 1.4rem, tracking `0.4em`.

**Labels.** Block, Outfit 600, 0.92rem, color `--navy`, 4px under the label.

**Cards.** `--card` fill, 1px `--line`, radius 16px, padding 24px on auth, shadow `0 1px 2px`.

**Tables.** Collapse borders. Header cells sticky, cream fill, uppercase muted labels. Body cells 0.85rem 1rem, bottom border `--line`. Row fills: `.bad` uses `--bad` / `--bad-ink`, `.check` uses `--check`, `.ok` uses `--ok`. Warning rows change the **text** to `--warn`; they do not paint a red fill.

**Errors.** A banner, not a one-line red sentence: `--bad` background, `--bad-ink` text, 10px radius, `role="alert"`.

**Badges.** Pill, teal wash, `--fill-ink`, 0.75rem, weight 700.

**Theme.** A script sets `data-theme` before paint. Stored key is `sfiq-theme` (`light` or `dark`). If nothing is stored, follow `prefers-color-scheme`. `?theme=light` or `?theme=dark` wins and is saved. The toggle button reads "Dark" or "Light" (the mode it will switch to) and sets `aria-pressed` when dark.

## Focus and accessibility

- `:focus-visible` is a 2px solid `--focus` ring, 2px offset. Do not remove it.
- Inputs add the ring and turn the border `--teal-deep`.
- A "Skip to content" link is visually off-screen until focused, then a pill on the card color.
- Body text stays 16px. Placeholder contrast uses `--muted` on `--control`.
- Status is never color alone. A waiting row still says "Waiting".
- `prefers-reduced-motion: reduce` turns off smooth scroll and the hint flash.
- Selection is `color-mix(in srgb, var(--teal) 35%, white)`.

## Touch

`--touch` is 40px. Buttons and inputs on a phone or a shared terminal are **44px**, and auth controls are **48px**. Table cells may use 36px when a full sheet has to fit. Anything a gloved hand hits on the floor is larger still (see below).

## Shop floor

The house palette still applies on the floor. What changes is size and contrast, not the colors.

**Kiosk tablet (landscape).** Queue buttons are at least 80px tall, full width of their column, with the primary gradient and `--fill-ink` text. Type on those buttons is about 2rem and up. The station name is Fraunces, display size (around 3rem). Ticket status, queue, reason, and note are at least 1.5rem. Cancel and close are at least 64px. Disabled queues use `--sand` and `--muted`, not a low-contrast gray on gray. Errors use the `--bad` banner at a large size. Keep the cream / navy / teal surfaces. A pure black screen with amber buttons is not this system.

**TV board (read from across the floor).** Fraunces for station names, at least 3rem. Ticket age is tabular. Prefer ink on paper or fill-ink on teal. One idea per line. No utility-bar density, no 12px labels.

**Andon and ticket status.** Map the floor states onto the status tokens:

| State | Token | Meaning |
|---|---|---|
| Waiting | `--check` | Called, nobody has taken it |
| Accepted | `--ok` | Someone has it |
| Started | `--teal-wash` | Work is underway |
| Overdue, not yet escalated | `--check` fill, `--lamp-amber` edge | Needs a look |
| Escalated | `--bad` fill, `--bad-ink` text, `--bad-line` edge | Level above 0 |
| Saved / completed | `--saved` as text | Confirmation, not a light |
| Rejected, cancelled | `--muted` | Leave the board; do not light it |

Govee lamps can only show a few colors. When a lamp and a screen both show state, the screen uses the washes above. A lamp dot is too small for those washes, so the dot uses `--saved` (green), `--lamp-amber` (yellow: `#b8860b` light, `#e0b44a` dark), and `--bad-line` (red). Off is `--sand`.

## Do not

- Restyle toward Shop Floor IQ: generic admin blue, dense gray panels, 13px body text, square corners on every control.
- Use `--warn` as a large background. It is a text color. The fill for a bad state is `--bad`.
- Put body copy in Fraunces, or headings in Outfit.
- Ship the font files in git. Load Outfit and Fraunces from Google Fonts.
- Drop the focus ring, or rely on color without a word for status.
- Put the logo on the dark navy with no chip. The mark disappears.
