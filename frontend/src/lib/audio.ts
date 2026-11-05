import type * as audio from '../../bindings/devices/internal/audio';

export type ProfileKind = 'a2dp' | 'hfp' | 'off' | '';

// Jenis profil card Bluetooth dari namanya, mis. "a2dp-sink-sbc_xq" atau
// "headset-head-unit-msbc".
export function profileKind(name: string): ProfileKind {
  if (name === 'off') return 'off';
  if (name.startsWith('a2dp')) return 'a2dp';
  if (name.startsWith('headset') || name.includes('hfp') || name.includes('hsp')) return 'hfp';
  return '';
}

export function profileLabel(p: audio.Profile): string {
  return p.name === 'off' ? 'Mati' : p.description;
}

// Penjelasan singkat untuk profil Bluetooth yang sering membingungkan.
export function profileHint(c: audio.Card): string {
  if (c.bus !== 'bluetooth') return '';
  switch (profileKind(c.activeProfile)) {
    case 'a2dp':
      return 'A2DP: kualitas suara tinggi, mikrofon headset tidak aktif.';
    case 'hfp':
      return 'HFP/HSP: mikrofon aktif, kualitas suara lebih rendah (untuk panggilan).';
    default:
      return '';
  }
}
