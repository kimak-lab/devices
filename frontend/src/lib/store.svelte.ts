import { Events } from '@wailsio/runtime';
import { setLanguage, tr } from './i18n.svelte';
import * as bluetooth from '../../bindings/devices/internal/bluetooth';
import * as network from '../../bindings/devices/internal/network';
import * as power from '../../bindings/devices/internal/power';
import * as usb from '../../bindings/devices/internal/usb';
import * as audio from '../../bindings/devices/internal/audio';
import * as settings from '../../bindings/devices/internal/settings';
import * as update from '../../bindings/devices/internal/update';
import { AudioState, AudioStreams, BatteryState, BluetoothPairing, BluetoothState, NetworkState, UpdateState, UsbState } from '../../bindings/events';

// Global app state. Each section is loaded once at startup, then replaced as a
// whole whenever the backend emits a change event.
export const app = $state({
  bluetooth: null as bluetooth.State | null,
  network: null as network.State | null,
  power: null as power.State | null,
  usb: null as usb.State | null,
  audio: null as audio.State | null,
  streams: null as audio.StreamState | null,
  pairing: null as bluetooth.PairingPrompt | null,
  settings: null as settings.State | null,
  update: null as update.State | null,
  version: '',
});

export const toasts = $state<{ id: number; kind: 'error' | 'info'; text: string }[]>([]);
let toastSeq = 0;

export function toast(text: string, kind: 'error' | 'info' = 'info') {
  const id = ++toastSeq;
  toasts.push({ id, kind, text });
  setTimeout(() => {
    const i = toasts.findIndex((t) => t.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, kind === 'error' ? 7000 : 3500);
}

export function errorText(err: unknown): string {
  if (err && typeof err === 'object' && 'message' in err) return tr(String((err as Error).message));
  return tr(String(err));
}

// Runs a backend action and shows a toast if it fails.
export async function run<T>(fn: () => Promise<T>, okMessage?: string): Promise<T | undefined> {
  try {
    const r = await fn();
    if (okMessage) toast(okMessage);
    return r;
  } catch (err) {
    toast(errorText(err), 'error');
    return undefined;
  }
}

let started = false;

export function start() {
  if (started) return;
  started = true;

  Events.On(BluetoothState, (ev) => (app.bluetooth = ev.data));
  Events.On(NetworkState, (ev) => (app.network = ev.data));
  Events.On(BatteryState, (ev) => (app.power = ev.data));
  Events.On(UsbState, (ev) => (app.usb = ev.data));
  Events.On(AudioState, (ev) => (app.audio = ev.data));
  Events.On(AudioStreams, (ev) => (app.streams = ev.data));
  Events.On(UpdateState, (ev) => (app.update = ev.data));
  Events.On(BluetoothPairing, (ev) => {
    app.pairing = ev.data.kind === 'close' ? null : ev.data;
  });

  update.Service.Version().then((v) => (app.version = v));
  refreshAll();
}

export function showSettings(s: settings.State) {
  app.settings = s;
  setLanguage(s.locale);
}

export function refreshAll() {
  bluetooth.Service.GetState().then((s) => (app.bluetooth = s));
  network.Service.GetState().then((s) => (app.network = s));
  power.Service.GetState().then((s) => (app.power = s));
  usb.Service.GetState().then((s) => (app.usb = s));
  audio.Service.GetState().then((s) => (app.audio = s));
  audio.Service.GetStreams().then((s) => (app.streams = s));
  settings.Service.GetState().then(showSettings);
  update.Service.GetState().then((s) => (app.update = s));
}
