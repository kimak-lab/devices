import type * as power from '../../bindings/devices/internal/power';
import type { IconName } from './Icon.svelte';

export const stateLabel: Record<string, string> = {
  charging: 'Charging',
  discharging: 'In use',
  'fully-charged': 'Fully charged',
  empty: 'Empty',
  'pending-charge': 'Waiting to charge',
  'pending-discharge': 'Pending',
  unknown: '',
};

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

export const kindLabel: Record<string, string> = {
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

function duration(sec: number): string {
  if (!sec) return '';
  const h = Math.floor(sec / 3600);
  const m = Math.round((sec % 3600) / 60);
  if (h === 0) return `${m} min`;
  return m ? `${h} h ${m} min` : `${h} h`;
}

export function timeText(b: power.Battery): string {
  if (b.state === 'charging' && b.timeToFull) return `Full in ${duration(b.timeToFull)}`;
  if (b.state === 'discharging' && b.timeToEmpty) return `${duration(b.timeToEmpty)} remaining`;
  return '';
}
