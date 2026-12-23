<script lang="ts">
  import * as performance from '../../bindings/devices/internal/performance';
  import Icon from '../lib/Icon.svelte';
  import LineChart from '../lib/LineChart.svelte';
  import Select from '../lib/Select.svelte';
  import {
    bytes,
    celsius,
    clock,
    gpuSample,
    gpuUsage,
    memoryUsage,
    percent,
    usedOf,
    watchPerformance,
    type Point,
  } from '../lib/performance.svelte';
  import { t, tr } from '../lib/i18n.svelte';
  import { page } from '../lib/visible.svelte';

  type Fact = [label: string, value: string];
  type Order = 'cpu' | 'memory';

  const PROCESS_INTERVAL = 2000;
  const orders = $derived([
    { value: 'cpu', label: t('Most CPU') },
    { value: 'memory', label: t('Most memory') },
  ]);

  const perf = watchPerformance();
  const info = $derived(perf.info);
  const now = $derived(perf.sample);
  const gpus = $derived(info?.gpus ?? []);

  let order = $state<Order>('cpu');
  let processes = $state.raw<performance.Process[] | null>(null);
  let failed = $state(false);

  $effect(() => {
    const sortBy = order;
    if (!page.visible) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;

    async function load() {
      let list: performance.Process[] | null = null;
      try {
        list = (await performance.Service.GetProcesses(sortBy)) ?? [];
      } catch {}
      if (stopped) return;
      failed = !list;
      if (list) processes = list;
      // CPU usage needs a second sample, so do not wait long for it.
      timer = setTimeout(load, list?.some((p) => p.cpu === null) ? PROCESS_INTERVAL / 2 : PROCESS_INTERVAL);
    }

    load();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  });

  function gpuFacts(g: performance.GPU): Fact[] {
    const u = gpuSample(now, g.id);
    return [
      [t('Temperature'), celsius(u?.temperature)],
      [g.driver === 'amdgpu' ? t('Video memory') : t('Memory'), usedOf(u?.memoryUsed, u?.memoryTotal)],
      [t('Shared memory'), usedOf(u?.sharedUsed, u?.sharedTotal)],
      [t('Driver'), g.driver],
      [t('PCI address'), g.id],
    ];
  }
</script>

{#snippet card(title: string, name: string, value: string, points: Point[], facts: Fact[], note = '')}
  <section class="card panel">
    <div class="top">
      <div class="names">
        <h2>{title}</h2>
        {#if name}<div class="muted name" title={name}>{name}</div>{/if}
      </div>
      <div class="big">{value}{#if value !== t('Asleep')}<span>%</span>{/if}</div>
    </div>
    <LineChart {points} label={t('{title} usage', { title })} />
    {@render details(facts)}
    {#if note}<div class="faint note">{tr(note)}</div>{/if}
  </section>
{/snippet}

{#snippet details(facts: Fact[])}
  <dl class="facts columns">
    {#each facts.filter(([, v]) => v) as [label, v] (label)}
      <div><dt>{label}</dt><dd>{v}</dd></div>
    {/each}
  </dl>
{/snippet}

{#if !info || !now}
  <div class="empty">{t('Loading…')}</div>
{:else}
  <div class="stack">
    {@render card('CPU', info.cpuModel, percent(now.cpu.usage), perf.points((s) => s.cpu.usage), [
      [t('Temperature'), celsius(now.cpu.temperature)],
      [t('Speed'), clock(now.cpu.mhz)],
      [t('Cores'), t('{cores} cores, {threads} threads', { cores: info.cores, threads: info.threads })],
    ])}

    {@render card(t('Memory'), '', percent(memoryUsage(now)), perf.points(memoryUsage), [
      [t('Used'), usedOf(now.memory.used, now.memory.total)],
      [t('Available'), bytes(now.memory.total - now.memory.used)],
      [t('Swap'), now.memory.swapTotal ? usedOf(now.memory.swapUsed, now.memory.swapTotal) : t('None')],
    ])}

    {#each gpus as g (g.id)}
      {@const name = `${g.vendor} ${g.name}`.trim()}
      {#if g.measurable}
        {@const u = gpuSample(now, g.id)}
        {@render card('GPU', name, u?.asleep ? t('Asleep') : percent(u?.usage), perf.points(gpuUsage(g.id)), gpuFacts(g), g.note)}
      {:else}
        <section class="card panel">
          <div class="names">
            <h2>GPU</h2>
            <div class="muted name" title={name}>{name}</div>
          </div>
          <div class="notice"><Icon name="info" />{tr(g.note)}</div>
          {@render details(gpuFacts(g))}
        </section>
      {/if}
    {/each}
  </div>

  <div class="section-title processes-title">
    {t('Top processes')}
    <div class="order">
      <Select small label={t('Sort processes by')} value={order} options={orders} onchange={(v) => (order = v as Order)} />
    </div>
  </div>
  <div class="card processes">
    {#if processes?.length}
      <table>
        <thead>
          <tr>
            <th scope="col">{t('Name')}</th>
            <th scope="col" class="number pid">PID</th>
            <th scope="col" class="number" aria-sort={order === 'cpu' ? 'descending' : undefined}>CPU</th>
            <th scope="col" class="number" aria-sort={order === 'memory' ? 'descending' : undefined}>{t('Memory')}</th>
          </tr>
        </thead>
        <tbody>
          {#each processes as p (p.pid)}
            <tr>
              <td class="process" title={p.name}>{p.name}</td>
              <td class="number pid faint">{p.pid}</td>
              <td class="number">{p.cpu === null ? '–' : `${p.cpu.toFixed(1)}%`}</td>
              <td class="number">{bytes(p.memory)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    {:else}
      <div class="empty">{failed ? t('Cannot read the running processes.') : processes ? t('No processes found.') : t('Loading…')}</div>
    {/if}
  </div>
{/if}

<style>
  .stack {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .panel {
    padding: 16px 20px 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  .top {
    display: flex;
    align-items: flex-start;
    gap: 16px;
  }
  .names {
    flex: 1;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
  }
  .name {
    font-size: 12.5px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .big {
    font-size: 30px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    line-height: 1.1;
  }
  .big span {
    font-size: 16px;
    color: var(--text-3);
    margin-left: 2px;
  }
  .columns {
    --label-width: 104px;
    padding: 0;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    column-gap: 24px;
  }
  .columns dd {
    font-variant-numeric: tabular-nums;
  }
  .note {
    font-size: 12.5px;
  }

  .processes-title {
    min-height: 26px;
  }
  .order {
    margin-left: auto;
    letter-spacing: normal;
    text-transform: none;
  }
  .processes {
    overflow: hidden;
  }
  table {
    width: 100%;
    table-layout: fixed;
    border-collapse: collapse;
    font-size: 13px;
  }
  th,
  td {
    height: 36px;
    padding: 0 16px;
    text-align: left;
  }
  th {
    font-size: 12px;
    font-weight: 600;
    color: var(--text-3);
  }
  th[aria-sort] {
    color: var(--text);
  }
  tbody tr {
    border-top: 1px solid var(--border);
  }
  .number {
    width: 104px;
    text-align: right;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .process {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
