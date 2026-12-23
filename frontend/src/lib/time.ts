// Describes how long ago a Unix time in seconds was. Pass now, in milliseconds,
// to keep the text current from a reactive clock.
export function ago(ts: number, now = Date.now()): string {
  if (!ts) return '';
  const s = Math.max(0, Math.round(now / 1000 - ts));
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  return `${Math.floor(s / 3600)} h ago`;
}
