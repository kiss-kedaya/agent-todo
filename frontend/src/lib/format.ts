function pad2(n: number): string {
  return n < 10 ? `0${n}` : String(n);
}

/**
 * Formats an RFC3339 UTC timestamp string into crisp tabular YYYY-MM-DD HH:mm:ss
 * in the user's local timezone so desktop sticky-note entries are immediately legible.
 */
export function formatTimestamp(raw: string | null | undefined): string {
  if (!raw) {
    return '未完成';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return raw;
  }
  const y = d.getFullYear();
  const m = pad2(d.getMonth() + 1);
  const day = pad2(d.getDate());
  const hh = pad2(d.getHours());
  const mm = pad2(d.getMinutes());
  const ss = pad2(d.getSeconds());
  return `${y}-${m}-${day} ${hh}:${mm}:${ss}`;
}

/**
 * Formats compact timeline rail marker (HH:mm).
 */
export function formatRailTime(raw: string | null | undefined): string {
  if (!raw) {
    return '--:--';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return '--:--';
  }
  return `${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

/**
 * Formats timeline rail date badge (MM-DD).
 */
export function formatRailDate(raw: string | null | undefined): string {
  if (!raw) {
    return '';
  }
  const d = new Date(raw);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  return `${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

export function formatError(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === 'string') {
    return err;
  }
  try {
    return JSON.stringify(err);
  } catch {
    return String(err);
  }
}
