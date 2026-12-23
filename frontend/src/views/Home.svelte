<script lang="ts">
  import * as network from '../../bindings/devices/internal/network';
  import Icon, { bluezIcon, type IconName } from '../lib/Icon.svelte';
  import LineChart from '../lib/LineChart.svelte';
  import Meter from '../lib/Meter.svelte';
  import NodeVolume from '../lib/NodeVolume.svelte';
  import { kindIcon, kindText, stateText, timeText } from '../lib/battery';
  import { batteryInfo, batteryLevel, upowerBattery } from '../lib/bt';
  import { rate, signal, speed, status } from '../lib/network';
  import {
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
  import { app, run } from '../lib/store.svelte';
  import { watchTraffic } from '../lib/traffic.svelte';
  import { usbIcon } from '../lib/usb';
  import { t, tr } from '../lib/i18n.svelte';

  type Target = 'performance' | 'bluetooth' | 'network' | 'battery' | 'usb' | 'audio';
  type Item = {
    key: string;
    name: string;
    icon: IconName;
    via: string;
    battery: number | null;
    charging: boolean;
    tab: Target;
  };

  let { onOpen }: { onOpen: (tab: Target) => void } = $props();

  const traffic = watchTraffic();
  const perf = watchPerformance();
  let radioBusy = $state(false);

  // Network
  const net = $derived(app.network);
  const adapters = $derived(net?.devices ?? []);
  const online = $derived(adapters.filter((d) => d.state === 'connected'));
  const pending = $derived(adapters.find((d) => d.state === 'connecting'));
  const hasWifi = $derived(adapters.some((d) => d.kind === 'wifi'));

  async function toggleWifi() {
    const enabled = !net?.wifiEnabled;
    radioBusy = true;
    await run(() => network.Service.SetWifiEnabled(enabled));
    radioBusy = false;
  }

  // Performance
  const usage = $derived(perf.sample);
  const gpus = $derived((perf.info?.gpus ?? []).filter((g) => g.measurable));

  // Battery
  const batteries = $derived(app.power?.batteries ?? []);
  const laptop = $derived(batteries.filter((b) => b.powerSupply));
  const peripherals = $derived(batteries.filter((b) => !b.powerSupply));
  const laptopName = (model: string) => (model === 'Primary' ? t('Laptop battery') : tr(model));

  // Sound
  const sink = $derived((app.audio?.sinks ?? []).find((n) => n.isDefault));
  const source = $derived((app.audio?.sources ?? []).find((n) => n.isDefault));

  // Connected devices: Bluetooth, then USB, then whatever else reports a battery,
  // such as a mouse behind a wireless receiver.
  const bluetoothOff = $derived(!!app.bluetooth?.adapters?.length && !app.bluetooth.adapters.some((a) => a.powered));

  const items = $derived.by<Item[]>(() => {
    const listed = new Set<string>();
    const out: Item[] = [];

    for (const d of app.bluetooth?.devices ?? []) {
      const up = upowerBattery(d);
      if (up) listed.add(up.path);
      if (!d.connected) continue;
      out.push({
        key: d.path,
        name: d.name,
        icon: bluezIcon(d.icon),
        via: 'Bluetooth',
        battery: batteryInfo(d)?.percentage ?? null,
        charging: up?.state === 'charging',
        tab: 'bluetooth',
      });
    }

    // Built-in devices, such as the webcam, are left to the USB tab.
    for (const d of app.usb?.devices ?? []) {
      if (d.isHub || d.removable === 'fixed') continue;
      const up = d.serial ? peripherals.find((b) => b.serial === d.serial) : undefined;
      if (up) listed.add(up.path);
      out.push({
        key: `usb ${d.id}`,
        name: d.product,
        icon: usbIcon(d),
        via: 'USB',
        battery: up ? Math.round(up.percentage) : null,
        charging: up?.state === 'charging',
        tab: 'usb',
      });
    }

    for (const b of peripherals) {
      if (listed.has(b.path)) continue;
      out.push({
        key: b.path,
        name: b.model,
        icon: kindIcon[b.kind] ?? 'battery',
        via: kindText(b.kind) || t('Wireless'),
        battery: Math.round(b.percentage),
        charging: b.state === 'charging',
        tab: 'battery',
      });
    }
    return out;
  });

  const lowBattery = $derived(app.settings?.lowBattery ?? 15);
  const low = $derived([
    ...laptop
      .filter((b) => b.state === 'discharging' && b.percentage <= lowBattery)
      .map((b) => ({ key: b.path, name: laptopName(b.model), battery: Math.round(b.percentage), tab: 'battery' as Target })),
    ...items.flatMap((i) => (i.battery !== null && i.battery <= lowBattery && !i.charging ? [{ key: i.key, name: t('{name} battery', { name: i.name }), battery: i.battery, tab: i.tab }] : [])),
  ]);
</script>

{#snippet heading(title: string, tab: Target)}
  <button class="heading" onclick={() => onOpen(tab)}>
    {title}<span class="chev"><Icon name="chevron" size={14} /></span>
  </button>
{/snippet}

{#snippet usageCard(title: string, value: string, points: Point[], details: string[])}
  <section class="card panel">
    {@render heading(title, 'performance')}
    <div class="big">{value}<span>%</span></div>
    <LineChart {points} label={t('{title} usage', { title })} height={56} compact />
    <div class="row-sub">
      {#each details.filter(Boolean) as d, i (i)}<span class:faint={i > 0}>{d}</span>{/each}
    </div>
  </section>
{/snippet}

{#each low as l (l.key)}
  <div class="notice glass danger low">
    <Icon name="alert" />
    <span>{t('{name} is low ({level}%)', { name: l.name, level: l.battery })}</span>
    <button class="link" onclick={() => onOpen(l.tab)}>{t('View')}</button>
  </div>
{/each}

<div class="cards">
  {#each laptop as b (b.path)}
    {@const pct = Math.round(b.percentage)}
    <section class="card panel">
      {@render heading(laptopName(b.model), 'battery')}
      <div class="big {batteryLevel(pct)}">{pct}<span>%</span></div>
      <Meter value={pct} height={10} />
      <div class="row-sub">
        <span class="inline">
          {#if b.state === 'charging'}<Icon name="zap" size={13} />{/if}{stateText(b.state)}
        </span>
        {#if timeText(b)}<span class="faint">{timeText(b)}</span>{/if}
      </div>
    </section>
  {/each}

  <section class="card panel">
    <div class="panel-top">
      {@render heading(t('Network'), 'network')}
      {#if net?.available && hasWifi}
        <span class="faint small">Wi-Fi</span>
        <button
          class="switch"
          role="switch"
          aria-checked={net.wifiEnabled}
          aria-label="Wi-Fi"
          disabled={radioBusy || !net.wifiHardwareEnabled}
          onclick={toggleWifi}
        ></button>
      {/if}
    </div>

    {#if !net}
      <div class="muted">{t('Loading…')}</div>
    {:else if !net.available}
      <div class="muted">{tr(net.error)}</div>
    {:else}
      {#each online as d (d.path)}
        {@const active = (d.networks ?? []).find((n) => n.active)}
        {@const r = traffic.rates[d.interface]}
        <div class="connection">
          <div class="row-title">{(active?.ssid ?? d.connectionName) || d.interface}</div>
          <div class="row-sub">
            <span>{d.kind === 'wifi' ? 'Wi-Fi' : 'Ethernet'}</span>
            {#if active}<span class="faint">{signal(active.strength)}</span>{/if}
            {#if d.speedMbps}<span class="faint" title={t('Link speed')}>{t('{speed} link', { speed: speed(d.speedMbps) })}</span>{/if}
          </div>
          <dl class="rates">
            <div>
              <dt><Icon name="arrow-down" size={14} />{t('Download')}</dt>
              <dd>{r ? rate(r.down) : '–'}</dd>
            </div>
            <div>
              <dt><Icon name="arrow-up" size={14} />{t('Upload')}</dt>
              <dd>{r ? rate(r.up) : '–'}</dd>
            </div>
          </dl>
        </div>
      {:else}
        <div>
          <div class="row-title">{pending ? status(pending) : t('Not connected')}</div>
          <div class="row-sub">{adapters.length ? t('Open Network to connect.') : t('No Ethernet or Wi-Fi adapter detected.')}</div>
        </div>
      {/each}
    {/if}
  </section>
</div>

<div class="cards usage">
  {@render usageCard('CPU', percent(usage?.cpu.usage), perf.points((s) => s.cpu.usage), [
    celsius(usage?.cpu.temperature),
    clock(usage?.cpu.mhz),
  ])}
  {@render usageCard(t('Memory'), percent(usage && memoryUsage(usage)), perf.points(memoryUsage), [
    usedOf(usage?.memory.used, usage?.memory.total),
  ])}
  {#each gpus as g (g.id)}
    {@const u = gpuSample(usage, g.id)}
    {@render usageCard(gpus.length > 1 ? `GPU (${g.vendor})` : 'GPU', percent(u?.usage), perf.points(gpuUsage(g.id)), [
      u?.asleep ? t('Asleep') : celsius(u?.temperature),
    ])}
  {/each}
</div>

{#if app.audio}
  <section class="card panel sound">
    {@render heading(t('Sound'), 'audio')}
    {#if !app.audio.available}
      <div class="muted">{tr(app.audio.error)}</div>
    {:else}
      {#if sink}
        <div class="channel">
          <div class="channel-name"><span class="faint small">{t('Output')}</span><div class="row-title">{sink.description}</div></div>
          <NodeVolume kind="sink" node={sink} />
        </div>
      {/if}
      {#if source}
        <div class="channel">
          <div class="channel-name"><span class="faint small">{t('Input')}</span><div class="row-title">{source.description}</div></div>
          <NodeVolume kind="source" node={source} />
        </div>
      {/if}
      {#if !sink && !source}<div class="muted">{t('No default output or input.')}</div>{/if}
    {/if}
  </section>
{/if}

<div class="section-title">
  {t('Connected devices')}
  {#if bluetoothOff}<button class="link off" onclick={() => onOpen('bluetooth')}>{t('Bluetooth is off')}</button>{/if}
</div>
<div class="card list">
  {#each items as i (i.key)}
    <button class="row" onclick={() => onOpen(i.tab)}>
      <div class="row-icon on"><Icon name={i.icon} /></div>
      <div class="row-main">
        <div class="row-title">{i.name}</div>
        <div class="row-sub">{i.via}</div>
      </div>
      {#if i.battery !== null}
        <div class="side">
          <div class="pct {batteryLevel(i.battery)}">
            {#if i.charging}<Icon name="zap" size={13} />{/if}{i.battery}%
          </div>
          <Meter value={i.battery} />
        </div>
      {/if}
    </button>
  {:else}
    <div class="empty">{app.bluetooth && app.usb ? t('No Bluetooth or USB devices connected.') : t('Loading…')}</div>
  {/each}
</div>

<style>
  .low {
    margin-bottom: 14px;
  }
  .low span {
    flex: 1;
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 14px;
  }
  /* Narrow enough for three in a row in the smallest window. */
  .usage {
    grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
    margin-top: 14px;
  }
  .panel {
    padding: 16px 20px 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
  }
  .sound {
    margin-top: 14px;
  }
  .panel-top {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .panel-top .heading {
    margin-right: auto;
  }
  .heading {
    align-self: flex-start;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-height: 24px;
    padding: 0;
    border: none;
    background: none;
    color: var(--text-2);
    font-weight: 600;
  }
  .heading:hover {
    color: var(--accent);
  }
  .chev {
    display: grid;
    transform: rotate(-90deg);
  }
  .small {
    font-size: 12px;
  }
  .inline {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }

  .big {
    font-size: 36px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
    line-height: 1;
  }
  .big span {
    font-size: 18px;
    color: var(--text-3);
    margin-left: 2px;
  }
  .big.danger,
  .pct.danger {
    color: var(--danger);
  }
  .big.warn,
  .pct.warn {
    color: var(--warn);
  }

  .connection + .connection {
    padding-top: 12px;
    border-top: 1px solid var(--border);
  }
  .rates {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    margin: 10px 0 0;
  }
  .rates dt {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--text-3);
  }
  .rates dd {
    margin: 0;
    font-size: 18px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }

  .channel {
    display: grid;
    grid-template-columns: minmax(0, 220px) minmax(0, 1fr);
    align-items: center;
    gap: 4px 20px;
  }
  .channel-name {
    min-width: 0;
  }
  @media (max-width: 860px) {
    .channel {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  .off {
    margin-left: auto;
    font-weight: 400;
    letter-spacing: normal;
    text-transform: none;
  }
  .list .row {
    width: 100%;
    border-width: 0;
    background: transparent;
    text-align: left;
  }
  .list .row + .row {
    border-top: 1px solid var(--border);
  }
  .list .row:hover {
    background: var(--surface-2);
  }
  .side {
    width: 120px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    align-items: flex-end;
  }
  .pct {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
</style>
