import * as network from '../../bindings/devices/internal/network';
import { page } from './visible.svelte';

const INTERVAL = 1000;

// Bytes per second.
export type Rate = { down: number; up: number };

// Measures the current speed of each adapter, by interface name, for as long as
// the calling component is mounted and the window is on screen. An adapter has
// no rate until its second sample.
export function watchTraffic() {
  let rates = $state.raw<Record<string, Rate>>({});

  $effect(() => {
    if (!page.visible) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    let last = new Map<string, network.Traffic>();
    let lastTime = 0;

    async function sample() {
      try {
        const traffic = (await network.Service.GetTraffic()) ?? [];
        if (stopped) return;
        const now = performance.now();
        const seconds = (now - lastTime) / 1000;
        const next: Record<string, Rate> = {};
        for (const t of traffic) {
          const prev = last.get(t.interface);
          if (!prev) continue;
          // The counters start over when the driver resets the adapter.
          next[t.interface] = {
            down: Math.max(0, t.rxBytes - prev.rxBytes) / seconds,
            up: Math.max(0, t.txBytes - prev.txBytes) / seconds,
          };
        }
        rates = next;
        last = new Map(traffic.map((t) => [t.interface, t]));
        lastTime = now;
      } catch {
        rates = {};
      }
      if (!stopped) timer = setTimeout(sample, INTERVAL);
    }

    sample();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  });

  return {
    get rates() {
      return rates;
    },
  };
}
