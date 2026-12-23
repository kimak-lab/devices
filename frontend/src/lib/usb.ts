import type * as usb from '../../bindings/devices/internal/usb';
import type { IconName } from './Icon.svelte';

const classIcon: Record<string, IconName> = {
  HID: 'keyboard',
  Audio: 'speaker',
  Video: 'video',
  Storage: 'drive',
  Hub: 'hub',
  Wireless: 'wifi',
  Printer: 'printer',
  Communications: 'phone',
  Imaging: 'video',
};

export function usbIcon(d: usb.Device): IconName {
  // HID covers keyboards, mice, and gamepads, so guess from the product name.
  if (d.class === 'HID' && /mouse/i.test(d.product)) return 'mouse';
  if (d.class === 'HID' && /(game|pad|controller|joystick)/i.test(d.product)) return 'gamepad';
  if (d.class === 'Wireless' && (d.interfaces ?? []).some((i) => i.driver === 'btusb')) return 'bluetooth';
  return classIcon[d.class] ?? 'usb';
}
