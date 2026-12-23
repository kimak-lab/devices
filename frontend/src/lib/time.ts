import { t } from './i18n.svelte';

// Describes how long ago a Unix time in seconds was. Pass now, in milliseconds,
// to keep the text current from a reactive clock.
export function ago(ts: number, now = Date.now()): string {
  if (!ts) return '';
  const s = Math.max(0, Math.round(now / 1000 - ts));
  if (s < 60) return t('just now');
  if (s < 3600) return t('{n} min ago', { n: Math.floor(s / 60) });
  return t('{n} h ago', { n: Math.floor(s / 3600) });
}
