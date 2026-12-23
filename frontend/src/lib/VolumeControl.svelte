<script lang="ts">
  import Icon from './Icon.svelte';
  import { run } from './store.svelte';
  import { t } from './i18n.svelte';

  let {
    volume,
    mute,
    label,
    mic = false,
    onvolume,
    onmute,
  }: {
    volume: number;
    mute: boolean;
    /** What the volume belongs to, for screen readers. */
    label: string;
    /** Shows a microphone instead of a speaker. */
    mic?: boolean;
    onvolume: (percent: number) => Promise<void>;
    onmute: (mute: boolean) => Promise<void>;
  } = $props();

  const STEP = 5;
  const MAX = 150;

  // Local value shown while dragging, so that late backend events do not make
  // the slider jump.
  let dragging = $state<number | null>(null);
  let lastSent = 0;

  const vol = $derived(dragging ?? volume);

  function setVolume(value: number) {
    value = Math.max(0, Math.min(MAX, Math.round(value)));
    return run(() => onvolume(value));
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
    run(() => onmute(!mute));
  }

  // Snaps to the next multiple of STEP, e.g. 63 → 65 or 60.
  function nudge(dir: 1 | -1) {
    const base = dir > 0 ? Math.floor(volume / STEP) : Math.ceil(volume / STEP);
    setVolume((base + dir) * STEP);
  }

  const muteIcon = $derived(mic ? (mute ? 'mic-off' : 'mic') : mute ? 'volume-x' : 'volume');
</script>

<div class="volume">
  <button
    class="btn ghost icon-only mute"
    class:muted-btn={mute}
    title={mute ? t('Unmute') : t('Mute')}
    aria-pressed={mute}
    onclick={toggleMute}
  >
    <Icon name={muteIcon} size={17} />
  </button>
  <button class="btn ghost icon-only step" title={t('Decrease by {n}%', { n: STEP })} aria-label={t('Decrease volume')}
    disabled={volume <= 0} onclick={() => nudge(-1)}><Icon name="minus" size={15} /></button>
  <input
    type="range"
    min="0"
    max={MAX}
    step="1"
    value={vol}
    class:dim={mute}
    style:--ratio={Math.min(vol, MAX) / MAX}
    aria-label={t('Volume of {name}', { name: label })}
    aria-valuetext="{vol}%"
    oninput={(e) => onInput(+e.currentTarget.value)}
    onchange={(e) => onChange(+e.currentTarget.value)}
  />
  <button class="btn ghost icon-only step" title={t('Increase by {n}%', { n: STEP })} aria-label={t('Increase volume')}
    disabled={volume >= MAX} onclick={() => nudge(1)}><Icon name="plus" size={15} /></button>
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
    width: 28px;
    height: 28px;
    border-radius: 50%;
    color: var(--text-2);
  }
  .muted-btn {
    color: var(--danger);
  }
  /* A gap in the track marks 100% on the 0–150 scale, and the part above it is
     drawn in the warning color. */
  input {
    --over: var(--warn-fill);
    --full: calc(var(--thumb) / 2 + (100% - var(--thumb)) * 2 / 3);
  }
  .volume input::-webkit-slider-runnable-track {
    background:
      linear-gradient(
        to right,
        transparent calc(var(--full) - 1px),
        var(--popover) calc(var(--full) - 1px) calc(var(--full) + 1px),
        transparent calc(var(--full) + 1px)
      ),
      linear-gradient(
        to right,
        var(--fill) min(var(--pos), var(--full)),
        var(--over) min(var(--pos), var(--full)) var(--pos),
        var(--track) var(--pos)
      );
  }
  input.dim {
    --fill: var(--text-3);
    --over: var(--text-3);
    opacity: 0.55;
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
