import type * as audio from '../../bindings/devices/internal/audio';
import type * as bluetooth from '../../bindings/devices/internal/bluetooth';
import type * as power from '../../bindings/devices/internal/power';
import { app } from './store.svelte';

export type BatteryInfo = {
  percentage: number;
  // "bluez" is org.bluez.Battery1; "upower" is reported over HID.
  source: 'bluez' | 'upower';
  upower: power.Battery | null;
};

// UPower often knows the battery of Bluetooth HID devices (e.g. keyboards) that
// BlueZ does not expose through Battery1.
export function upowerBattery(d: bluetooth.Device): power.Battery | null {
  const mac = d.address.toLowerCase();
  return (
    (app.power?.batteries ?? []).find(
      (x) => x.serial.toLowerCase() === mac || x.nativePath.toLowerCase().includes(mac),
    ) ?? null
  );
}

// Returns the audio card of a Bluetooth headset or speaker.
export function audioCard(d: bluetooth.Device): audio.Card | null {
  const mac = d.address.toLowerCase();
  return (app.audio?.cards ?? []).find((c) => c.address.toLowerCase() === mac) ?? null;
}

export function batteryInfo(d: bluetooth.Device): BatteryInfo | null {
  const up = upowerBattery(d);
  if (d.battery !== null) return { percentage: d.battery, source: 'bluez', upower: up };
  if (up) return { percentage: Math.round(up.percentage), source: 'upower', upower: up };
  return null;
}

export function batteryLevel(p: number): 'danger' | 'warn' | 'ok' {
  if (p <= 15) return 'danger';
  if (p <= 30) return 'warn';
  return 'ok';
}
