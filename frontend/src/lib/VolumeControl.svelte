<script lang="ts">
  import * as audio from '../../bindings/devices/internal/audio';
  import Icon from './Icon.svelte';
  import { run } from './store.svelte';

  let { kind, node: n }: { kind: 'sink' | 'source'; node: audio.Node } = $props();

  const svc = audio.Service;
  const STEP = 5;

  // Selama slider digeser, tampilkan nilai lokal agar tidak "melompat"
  // karena event dari backend yang datang terlambat.
  let dragging = $state<number | null>(null);
  let lastSent = 0;

  const vol = $derived(dragging ?? n.volume);

  function setVolume(value: number) {
    value = Math.max(0, Math.min(150, Math.round(value)));
    return run(() => (kind === 'sink' ? svc.SetSinkVolume(n.name, value) : svc.SetSourceVolume(n.name, value)));
  }

  function onInput(value: number) {
    dragging = value;
    const now = performance.now();
    if (now - lastSent > 80) {
      lastSent = now;
      setVolume(value);
    }
  }

  async function onChange(value: number) {
    await setVolume(value);
    dragging = null;
  }

  function toggleMute() {
    run(() => (kind === 'sink' ? svc.SetSinkMute(n.name, !n.mute) : svc.SetSourceMute(n.name, !n.mute)));
  }

  // Tombol −/+ dibulatkan ke kelipatan STEP terdekat, mis. 63 → 65 / 60.
  function nudge(dir: 1 | -1) {
    const base = dir > 0 ? Math.floor(n.volume / STEP) : Math.ceil(n.volume / STEP);
    setVolume((base + dir) * STEP);
  }

  const muteIcon = $derived(
    n.mute ? (kind === 'sink' ? 'volume-x' : 'mic-off') : kind === 'sink' ? 'volume' : 'mic',
  );
</script>

<div class="volume">
  <button
    class="btn ghost icon-only mute"
    class:muted-btn={n.mute}
    title={n.mute ? 'Nyalakan suara' : 'Bisukan'}
    aria-pressed={n.mute}
    onclick={toggleMute}
  >
    <Icon name={muteIcon} size={17} />
  </button>
  <button class="btn ghost icon-only step" title="Turunkan {STEP}%" aria-label="Turunkan volume"
    disabled={n.volume <= 0} onclick={() => nudge(-1)}>−</button>
  <input
    type="range"
    min="0"
    max="150"
    step="1"
    value={vol}
    class:dim={n.mute}
    aria-label="Volume {n.description}"
    oninput={(e) => onInput(+e.currentTarget.value)}
    onchange={(e) => onChange(+e.currentTarget.value)}
  />
  <button class="btn ghost icon-only step" title="Naikkan {STEP}%" aria-label="Naikkan volume"
    disabled={n.volume >= 150} onclick={() => nudge(1)}>+</button>
  <span class="vol" class:over={vol > 100}>{vol}%</span>
</div>

<style>
  .volume {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 4px;
    max-width: 520px;
  }
  .mute {
    margin-left: -8px;
  }
  .step {
    font-size: 17px;
    font-weight: 600;
    line-height: 1;
    color: var(--text-2);
  }
  .muted-btn {
    color: var(--danger);
  }
  input.dim {
    opacity: 0.45;
  }
  .vol {
    width: 44px;
    text-align: right;
    font-variant-numeric: tabular-nums;
    font-size: 13px;
    color: var(--text-2);
  }
  .vol.over {
    color: var(--warn);
  }
</style>
