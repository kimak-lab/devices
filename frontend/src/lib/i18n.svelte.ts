// Translations. English is written in the code itself, and serves as the key.
import messages from '../../../internal/i18n/id.json';
import { id } from './locales/id';

export type Language = 'en' | 'id';
export type Key = keyof typeof id;

const backend: Record<string, string> = messages;

// The language comes from the settings. The last one is remembered here, so that
// the first paint already uses it.
export const i18n = $state<{ language: Language }>({ language: load() });

function load(): Language {
  try {
    if (localStorage.getItem('language') === 'id') return 'id';
  } catch {}
  return 'en';
}

export function setLanguage(language: string) {
  i18n.language = language === 'id' ? 'id' : 'en';
  document.documentElement.lang = i18n.language;
  try {
    localStorage.setItem('language', i18n.language);
  } catch {}
}

document.documentElement.lang = i18n.language;

/** Translates a text of the interface, and fills in its {names}. */
export function t(key: Key, values: Record<string, string | number> = {}): string {
  const text: string = i18n.language === 'id' ? id[key] : key;
  return text.replace(/\{(\w+)\}/g, (match, name) => `${values[name] ?? match}`);
}

/**
 * Translates a message from the backend, or returns it as is if it is unknown.
 * Keep in sync with Message in internal/i18n.
 */
export function tr(text: string): string {
  if (i18n.language !== 'id') return text;
  if (backend[text]) return backend[text];
  const colon = text.indexOf(': ');
  const known = colon > 0 && backend[`${text.slice(0, colon)}: {detail}`];
  // A function, because "$" has a meaning in a replacement string.
  return known ? known.replace('{detail}', () => text.slice(colon + 2)) : text;
}

/** For the date and time functions of the browser. */
export const locale = () => (i18n.language === 'id' ? 'id-ID' : 'en-GB');
