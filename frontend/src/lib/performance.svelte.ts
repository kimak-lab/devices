import * as performance from '../../bindings/devices/internal/performance';
import { t } from './i18n.svelte';
import { page } from './visible.svelte';

const INTERVAL = 1000;
// How far back the charts go.
export const WINDOW = 60_000;

export type Point = { time: number; value: number | null };

// Kept outside the components, so that the charts stay filled when switching
// between Home and Performance.
let info = $state.raw<performance.Info | null>(null);
let history = $state.raw<{ time: number; sample: performance.Sample }[]>([]);
let lastTime = 0;

// Measures CPU, memory, and graphics usage for as long as the calling component
// is mounted and the window is on screen. Pauses in between leave a gap in the
// history.
export function watchPerformance() {
  $effect(() => {
    if (!page.visible) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;

    async function sample() {
      try {
        info ??= await performance.Service.GetInfo();
        if (stopped) return;
        const s = await performance.Service.GetSample();
        const now = (lastTime = Date.now());
        history = [...history.filter((h) => h.time > now - WINDOW - 2 * INTERVAL && h.time <= now), { time: now, sample: s }];
      } catch {
        // Leaves a gap; the next sample may work.
      }
      if (!stopped) timer = setTimeout(sample, INTERVAL);
    }

    // Usage measured over a much shorter time than the interval would be noisy.
    timer = setTimeout(sample, Math.min(INTERVAL, Math.max(0, lastTime + INTERVAL - Date.now())));
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  });

  return {
    get info() {
      return info;
    },
    get sample() {
      return history.at(-1)?.sample ?? null;
    },
    points(pick: (s: performance.Sample) => number | null | undefined): Point[] {
      return history.map((h) => ({ time: h.time, value: pick(h.sample) ?? null }));
    },
  };
}

export const memoryUsage = (s: performance.Sample) => (s.memory.total ? (100 * s.memory.used) / s.memory.total : null);

export const gpuUsage = (id: string) => (s: performance.Sample) => gpuSample(s, id)?.usage;

export function gpuSample(s: performance.Sample | null, id: string): performance.GPUUsage | undefined {
  return s?.gpus?.find((g) => g.id === id);
}

const known = (v: number | null | undefined): v is number => v !== null && v !== undefined;

export const percent = (v: number | null | undefined) => (known(v) ? `${Math.round(v)}` : '–');

export const celsius = (v: number | null | undefined) => (known(v) ? `${Math.round(v)} °C` : '');

export const clock = (mhz: number | null | undefined) => (known(mhz) ? `${(mhz / 1000).toFixed(1)} GHz` : '');

export function bytes(b: number): string {
  return b < 999.5e6 ? `${Math.round(b / 1e6)} MB` : `${(b / 1e9).toFixed(1)} GB`;
}

// "1.8 of 2.1 GB", or an empty string if either value is missing.
export function usedOf(used: number | null | undefined, total: number | null | undefined): string {
  if (!known(used) || !known(total)) return '';
  const [u, all] = [bytes(used), bytes(total)];
  return t('{used} of {total}', { used: u.slice(-2) === all.slice(-2) ? u.slice(0, -3) : u, total: all });
}
