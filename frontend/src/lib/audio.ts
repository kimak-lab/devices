import type * as audio from '../../bindings/devices/internal/audio';
import { t } from './i18n.svelte';

export type ProfileKind = 'a2dp' | 'hfp' | 'off' | '';

// Classifies a card profile by name, e.g. "a2dp-sink-sbc_xq" or
// "headset-head-unit-msbc".
export function profileKind(name: string): ProfileKind {
  if (name === 'off') return 'off';
  if (name.startsWith('a2dp')) return 'a2dp';
  if (name.startsWith('headset') || name.includes('hfp') || name.includes('hsp')) return 'hfp';
  return '';
}

export function profileLabel(p: audio.Profile): string {
  return p.name === 'off' ? t('Off') : p.description;
}

// Explains the quality/microphone trade-off of the active Bluetooth profile.
export function profileHint(c: audio.Card): string {
  if (c.bus !== 'bluetooth') return '';
  switch (profileKind(c.activeProfile)) {
    case 'a2dp':
      return t('A2DP: high sound quality, headset microphone is inactive.');
    case 'hfp':
      return t('HFP/HSP: microphone is active, lower sound quality (for calls).');
    default:
      return '';
  }
}
