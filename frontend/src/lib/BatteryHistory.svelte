<script lang="ts">
  import type * as power from '../../bindings/devices/internal/power';

  // Garis satu seri: level baterai (%) terhadap waktu. Sumbu Y tetap 0–100
  // agar perubahan kecil tidak terlihat dramatis.
  let { points, hours }: { points: power.HistoryPoint[]; hours: number } = $props();

  const H = 132;
  const pad = { top: 10, right: 8, bottom: 22, left: 34 };

  let width = $state(480);
  let active = $state<number | null>(null);
  let showTable = $state(false);

  // Dihitung ulang setiap kali data baru datang.
  const now = $derived.by(() => {
    void points;
    return Math.round(Date.now() / 1000);
  });
  const t0 = $derived(now - hours * 3600);
  const visible = $derived(points.filter((p) => p.time >= t0));

  const innerW = $derived(Math.max(10, width - pad.left - pad.right));
  const innerH = H - pad.top - pad.bottom;

  const x = (t: number) => pad.left + ((t - t0) / (now - t0)) * innerW;
  const y = (v: number) => pad.top + (1 - v / 100) * innerH;

  const path = $derived.by(() => {
    if (!visible.length) return '';
    const pts = visible.map((p) => `${x(p.time).toFixed(1)},${y(p.percentage).toFixed(1)}`);
    // Perpanjang nilai terakhir sampai "sekarang".
    const last = visible[visible.length - 1];
    pts.push(`${x(now).toFixed(1)},${y(last.percentage).toFixed(1)}`);
    return 'M' + pts.join('L');
  });

  const dayTicks = $derived.by(() => {
    const ticks: { t: number; label: string }[] = [];
    const step = hours <= 24 ? 6 * 3600 : 24 * 3600;
    const d = new Date(t0 * 1000);
    if (step === 24 * 3600) d.setHours(24, 0, 0, 0);
    else d.setMinutes(0, 0, 0);
    for (let t = Math.ceil(d.getTime() / 1000); t < now; t += step) {
      const dt = new Date(t * 1000);
      ticks.push({
        t,
        label:
          step === 24 * 3600
            ? dt.toLocaleDateString('id-ID', { weekday: 'short' })
            : dt.toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' }),
      });
    }
    return ticks;
  });

  const stateLabel: Record<string, string> = {
    charging: 'Mengisi',
    discharging: 'Dipakai',
    'fully-charged': 'Penuh',
    empty: 'Habis',
    'pending-charge': 'Menunggu',
    'pending-discharge': 'Menunggu',
  };

  function fmt(t: number): string {
    return new Date(t * 1000).toLocaleString('id-ID', {
      weekday: 'short',
      day: 'numeric',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  function onMove(e: PointerEvent) {
    const rect = (e.currentTarget as SVGElement).getBoundingClientRect();
    const px = e.clientX - rect.left;
    let best = 0;
    let bestD = Infinity;
    visible.forEach((p, i) => {
      const d = Math.abs(x(p.time) - px);
      if (d < bestD) {
        bestD = d;
        best = i;
      }
    });
    active = visible.length ? best : null;
  }

  function onKey(e: KeyboardEvent) {
    if (!visible.length) return;
    if (e.key === 'ArrowLeft') active = Math.max(0, (active ?? visible.length) - 1);
    else if (e.key === 'ArrowRight') active = Math.min(visible.length - 1, (active ?? -1) + 1);
    else if (e.key === 'Escape') active = null;
    else return;
    e.preventDefault();
  }

  const activePoint = $derived(active !== null ? visible[active] : null);
  const summary = $derived.by(() => {
    if (!visible.length) return 'Tidak ada data';
    const vals = visible.map((p) => p.percentage);
    return `Level baterai ${hours / 24} hari terakhir, antara ${Math.min(...vals)}% dan ${Math.max(...vals)}%`;
  });
</script>

<div class="chart" bind:clientWidth={width}>
  {#if visible.length < 2}
    <div class="empty-chart faint">Belum cukup riwayat untuk ditampilkan.</div>
  {:else}
    <!-- Grafik bisa difokus & dinavigasi dengan panah kiri/kanan; tabel tersedia di bawah. -->
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <svg
      width={width}
      height={H}
      role="img"
      aria-label={summary}
      tabindex="0"
      onpointermove={onMove}
      onpointerleave={() => (active = null)}
      onkeydown={onKey}
      onblur={() => (active = null)}
    >
      {#each [0, 50, 100] as v (v)}
        <line class="grid" x1={pad.left} x2={pad.left + innerW} y1={y(v)} y2={y(v)} />
        <text class="axis" x={pad.left - 8} y={y(v)} text-anchor="end" dominant-baseline="middle">{v}%</text>
      {/each}
      {#each dayTicks as tk (tk.t)}
        <text class="axis" x={x(tk.t)} y={H - 6} text-anchor="middle">{tk.label}</text>
      {/each}

      <path class="line" d={path} />

      {#if activePoint}
        {@const cx = x(activePoint.time)}
        <line class="crosshair" x1={cx} x2={cx} y1={pad.top} y2={pad.top + innerH} />
        <circle class="dot" cx={cx} cy={y(activePoint.percentage)} r="4.5" />
      {/if}
    </svg>

    {#if activePoint}
      {@const cx = x(activePoint.time)}
      <div class="tip" style="left: {Math.min(Math.max(cx, 80), width - 80)}px" role="status">
        <div class="tip-val">{Math.round(activePoint.percentage)}%</div>
        <div class="tip-sub">{fmt(activePoint.time)}{stateLabel[activePoint.state] ? ` · ${stateLabel[activePoint.state]}` : ''}</div>
      </div>
    {/if}
  {/if}
</div>

{#if visible.length}
  <button class="link" onclick={() => (showTable = !showTable)} aria-expanded={showTable}>
    {showTable ? 'Sembunyikan tabel' : 'Lihat sebagai tabel'}
  </button>
  {#if showTable}
    <table>
      <thead><tr><th>Waktu</th><th>Level</th><th>Status</th></tr></thead>
      <tbody>
        {#each [...visible].reverse() as p (p.time)}
          <tr><td>{fmt(p.time)}</td><td>{Math.round(p.percentage)}%</td><td>{stateLabel[p.state] ?? p.state}</td></tr>
        {/each}
      </tbody>
    </table>
  {/if}
{/if}

<style>
  .chart {
    position: relative;
    width: 100%;
  }
  svg {
    display: block;
    outline: none;
    cursor: crosshair;
  }
  svg:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: 6px;
  }
  .grid {
    stroke: var(--border);
    stroke-width: 1;
  }
  .axis {
    fill: var(--text-3);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .line {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
    stroke-linejoin: round;
    stroke-linecap: round;
  }
  .crosshair {
    stroke: var(--text-3);
    stroke-width: 1;
  }
  .dot {
    fill: var(--accent);
    stroke: var(--surface);
    stroke-width: 2;
  }
  .tip {
    position: absolute;
    top: -6px;
    transform: translate(-50%, -100%);
    background: var(--surface);
    border: 1px solid var(--border);
    box-shadow: 0 4px 14px rgb(0 0 0 / 0.12);
    border-radius: var(--radius-sm);
    padding: 6px 10px;
    pointer-events: none;
    white-space: nowrap;
    z-index: 2;
  }
  .tip-val {
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .tip-sub {
    font-size: 12px;
    color: var(--text-2);
  }
  .empty-chart {
    padding: 18px 0;
    font-size: 13px;
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    margin-top: 6px;
    color: var(--accent);
    font-size: 12.5px;
  }
  table {
    margin-top: 8px;
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
    font-variant-numeric: tabular-nums;
    user-select: text;
  }
  th {
    text-align: left;
    font-weight: 600;
    color: var(--text-3);
  }
  th,
  td {
    padding: 4px 8px 4px 0;
    border-bottom: 1px solid var(--border);
  }
</style>
