<script lang="ts">
  // The last minute of one percentage. Time runs to the right, up to the newest
  // point.
  import { WINDOW, type Point } from './performance.svelte';
  import { t } from './i18n.svelte';

  let {
    points,
    label,
    height = 140,
    compact = false,
  }: {
    points: Point[];
    label: string;
    height?: number;
    /** Leaves out the axis labels. */
    compact?: boolean;
  } = $props();

  // Points further apart than this are not joined: nothing was measured between.
  const MAX_GAP = 2500;
  // Room for the line's width and the end marker.
  const PAD = 5;

  let width = $state(0);
  let pointer = $state<number | null>(null);

  const right = $derived(compact ? PAD : 40);
  const bottom = $derived(compact ? PAD : 22);
  const plotWidth = $derived(Math.max(0, width - PAD - right));
  const plotHeight = $derived(height - PAD - bottom);
  const base = $derived(PAD + plotHeight);
  const end = $derived(points.at(-1)?.time ?? 0);

  const y = (value: number) => base - (value / 100) * plotHeight;

  const marks = $derived(
    points
      .filter((p) => p.time >= end - WINDOW)
      .map((p) => ({ time: p.time, value: p.value, x: PAD + plotWidth * (1 - (end - p.time) / WINDOW) })),
  );
  const known = $derived(marks.flatMap((m) => (m.value === null ? [] : [{ time: m.time, x: m.x, value: m.value }])));

  const segments = $derived.by(() => {
    const out: { x: number; y: number }[][] = [];
    let last = -Infinity;
    for (const m of marks) {
      if (m.value === null) {
        last = -Infinity;
        continue;
      }
      if (m.time - last > MAX_GAP) out.push([]);
      out[out.length - 1].push({ x: m.x, y: y(m.value) });
      last = m.time;
    }
    return out;
  });

  // A single point becomes a line without length, which round caps show as a dot.
  const line = (s: { x: number; y: number }[]) =>
    `M${s.map((p) => `${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join('L')}${s.length === 1 ? 'h0' : ''}`;
  const area = (s: { x: number; y: number }[]) =>
    `${line(s)}L${s[s.length - 1].x.toFixed(1)} ${base}L${s[0].x.toFixed(1)} ${base}Z`;

  // Follows the pointer, not the point, because the line moves under it.
  const hovered = $derived.by(() => {
    if (pointer === null || !known.length) return null;
    const at = pointer;
    return known.reduce((a, b) => (Math.abs(b.x - at) < Math.abs(a.x - at) ? b : a));
  });
  const latest = $derived(marks.at(-1)?.value != null ? known.at(-1) : undefined);

  const ago = (time: number) => {
    const s = Math.round((end - time) / 1000);
    return s ? t('{n} s ago', { n: s }) : t('now');
  };

  const summary = $derived.by(() => {
    if (!known.length) return t('{label}: no measurements yet', { label });
    const values = known.map((k) => k.value);
    const average = values.reduce((a, b) => a + b, 0) / values.length;
    const shown = { label, average: Math.round(average), peak: Math.round(Math.max(...values)) };
    return latest
      ? t('{label}, last minute: {now}% now, average {average}%, peak {peak}%', { ...shown, now: Math.round(latest.value) })
      : t('{label}, last minute: average {average}%, peak {peak}%', shown);
  });
</script>

<!-- The pointer only adds detail; the label has the summary. -->
<div
  class="chart"
  style="height: {height}px"
  role="img"
  aria-label={summary}
  bind:clientWidth={width}
  onpointermove={(e) => (pointer = e.clientX - e.currentTarget.getBoundingClientRect().left)}
  onpointerleave={() => (pointer = null)}
>
  {#if width}
    <svg {width} {height} aria-hidden="true">
      {#each compact ? [0] : [0, 50, 100] as tick (tick)}
        <line class="grid" x1={PAD} x2={PAD + plotWidth} y1={y(tick)} y2={y(tick)} />
        {#if !compact}<text x={width} y={y(tick) + 4} text-anchor="end">{tick}%</text>{/if}
      {/each}
      {#if !compact}
        <text x={PAD} y={height - 5}>{t('{n} s ago', { n: 60 })}</text>
        <text x={PAD + plotWidth} y={height - 5} text-anchor="end">{t('Now')}</text>
      {/if}

      {#each segments as s, i (i)}
        <path class="area" d={area(s)} />
        <path class="line" d={line(s)} />
      {/each}

      {#if hovered}
        <line class="cursor" x1={hovered.x} x2={hovered.x} y1={PAD} y2={base} />
        <circle cx={hovered.x} cy={y(hovered.value)} r="4" />
      {:else if latest}
        <circle cx={latest.x} cy={y(latest.value)} r="4" />
      {/if}
    </svg>
    {#if hovered}
      <div class="tip" class:left={hovered.x > width / 2} style="left: {hovered.x}px">
        <strong>{Math.round(hovered.value)}%</strong>
        {ago(hovered.time)}
      </div>
    {/if}
  {/if}
</div>

<style>
  .chart {
    position: relative;
    min-width: 0;
  }
  svg {
    position: absolute;
    inset: 0;
    display: block;
  }
  .grid {
    stroke: var(--border);
  }
  .cursor {
    stroke: var(--text-3);
  }
  .line {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .area {
    fill: var(--accent);
    fill-opacity: 0.12;
  }
  circle {
    fill: var(--accent);
  }
  text {
    fill: var(--text-3);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .tip {
    position: absolute;
    top: 0;
    margin-left: 8px;
    padding: 2px 8px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--popover);
    color: var(--text-2);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    pointer-events: none;
  }
  .tip.left {
    margin-left: -8px;
    transform: translateX(-100%);
  }
  .tip strong {
    color: var(--text);
  }
</style>
