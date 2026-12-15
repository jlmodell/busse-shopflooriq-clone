/** One address or reason per line. Blank lines are dropped. */
export function lines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== "");
}

export function unlines(values: string[] | null | undefined): string {
  return (values ?? []).join("\n");
}

/** A blank or junk duration is 0 seconds. Negatives are not accepted. */
export function seconds(text: string): number {
  const trimmed = text.trim();
  if (trimmed === "") {
    return 0;
  }
  const value = Number(trimmed);
  if (!Number.isFinite(value) || value < 0) {
    return 0;
  }
  return Math.floor(value);
}

export function toggleId(ids: string[], id: string): string[] {
  return ids.includes(id) ? ids.filter((item) => item !== id) : [...ids, id];
}

/** 24-hour "HH:MM", which is how a shift and a break store a clock time. */
export function clock(text: string): boolean {
  return /^([01]\d|2[0-3]):[0-5]\d$/.test(text.trim());
}

/** Day numbers 0=Sunday through 6=Saturday, sorted, with junk dropped. */
export function dayNumbers(ids: string[]): number[] {
  const seen = new Set<number>();
  for (const id of ids) {
    const day = Number(id);
    if (Number.isInteger(day) && day >= 0 && day <= 6) {
      seen.add(day);
    }
  }
  return [...seen].sort((a, b) => a - b);
}

export type BreakSpan = { name: string; start: string; end: string };

/**
 * One break per line: a name, then a start time, then an end time.
 * The name may contain spaces. The last two words are the times.
 */
export function parseBreaks(
  text: string,
): { ok: true; breaks: BreakSpan[] } | { ok: false; line: string } {
  const breaks: BreakSpan[] = [];
  for (const line of lines(text)) {
    const parts = line.split(/\s+/);
    if (parts.length < 3) {
      return { ok: false, line };
    }
    const end = parts[parts.length - 1] ?? "";
    const start = parts[parts.length - 2] ?? "";
    const name = parts.slice(0, -2).join(" ");
    if (name === "" || !clock(start) || !clock(end)) {
      return { ok: false, line };
    }
    breaks.push({ name, start, end });
  }
  return { ok: true, breaks };
}

export function formatBreaks(breaks: BreakSpan[] | null | undefined): string {
  return (breaks ?? [])
    .map((item) => `${item.name} ${item.start} ${item.end}`)
    .join("\n");
}

export type LineOption = { id: string; label: string };

/**
 * Options for a station's line select. A saved line id that is not in the list
 * stays selectable, labelled with the id, so it is never silently dropped.
 */
export function lineOptions(
  all: { id: string; name: string }[],
  current: string,
): LineOption[] {
  const options = all.map((line) => ({ id: line.id, label: line.name }));
  const id = current.trim();
  if (id !== "" && !options.some((option) => option.id === id)) {
    options.unshift({ id, label: id });
  }
  return options;
}
