import type * as power from '../../bindings/devices/internal/power';
import { t, type Key } from './i18n.svelte';
import type { IconName } from './Icon.svelte';

const stateLabel: Record<string, Key> = {
  charging: 'Charging',
  discharging: 'In use',
  'fully-charged': 'Fully charged',
  empty: 'Empty',
  'pending-charge': 'Waiting to charge',
  'pending-discharge': 'Pending',
};

// Empty if UPower does not know the state.
export const stateText = (state: string) => (stateLabel[state] ? t(stateLabel[state]) : state === 'unknown' ? '' : state);

export const kindIcon: Record<string, IconName> = {
  keyboard: 'keyboard',
  mouse: 'mouse',
  touchpad: 'mouse',
  headset: 'headphones',
  headphones: 'headphones',
  speakers: 'speaker',
  'other-audio': 'speaker',
  phone: 'phone',
  tablet: 'phone',
  'gaming-input': 'gamepad',
  battery: 'laptop',
};

const kindLabel: Record<string, Key> = {
  keyboard: 'Keyboard',
  mouse: 'Mouse',
  touchpad: 'Touchpad',
  headset: 'Headset',
  headphones: 'Headphone',
  speakers: 'Speaker',
  phone: 'Phone',
  tablet: 'Tablet',
  'gaming-input': 'Game controller',
  pen: 'Stylus',
};

export const kindText = (kind: string) => (kindLabel[kind] ? t(kindLabel[kind]) : '');

function duration(sec: number): string {
  if (!sec) return '';
  const h = Math.floor(sec / 3600);
  const m = Math.round((sec % 3600) / 60);
  if (h === 0) return t('{m} min', { m });
  return m ? t('{h} h {m} min', { h, m }) : t('{h} h', { h });
}

export function timeText(b: power.Battery): string {
  if (b.state === 'charging' && b.timeToFull) return t('Full in {time}', { time: duration(b.timeToFull) });
  if (b.state === 'discharging' && b.timeToEmpty) return t('{time} remaining', { time: duration(b.timeToEmpty) });
  return '';
}
