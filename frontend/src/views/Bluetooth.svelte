<script lang="ts">
  import * as bluetooth from '../../bindings/devices/internal/bluetooth';
  import Icon, { bluezIcon } from '../lib/Icon.svelte';
  import { batteryInfo } from '../lib/bt';
  import { app, run } from '../lib/store.svelte';
  import BluetoothDetail from './BluetoothDetail.svelte';
  import { t, tr } from '../lib/i18n.svelte';

  const bt = bluetooth.Service;

  // Label of the action in progress, by device path.
  let busy = $state<Record<string, string>>({});
  let confirmRemove = $state<string | null>(null);
  let adapterBusy = $state(false);
  // Path of the device open in the detail view.
  let selected = $state<string | null>(null);

  const bs = $derived(app.bluetooth);
  const adapter = $derived(bs?.adapters?.[0] ?? null);
  const devices = $derived(bs?.devices ?? []);
  const connected = $derived(devices.filter((d) => d.connected));
  const saved = $derived(devices.filter((d) => d.paired && !d.connected));
  const found = $derived(
    devices
      .filter((d) => !d.paired && !d.connected && (d.rssi !== null || adapter?.discovering))
      .sort((a, b) => (b.rssi ?? -999) - (a.rssi ?? -999)),
  );

  // Becomes null, returning to the list, when the open device disappears.
  const selectedDevice = $derived(devices.find((d) => d.path === selected) ?? null);

  function batteryOf(d: bluetooth.Device): number | null {
    return batteryInfo(d)?.percentage ?? null;
  }

  async function act(d: bluetooth.Device, label: string, fn: () => Promise<void>, ok?: string) {
    busy[d.path] = label;
    try {
      await run(fn, ok);
    } finally {
      delete busy[d.path];
    }
  }

  const connect = (d: bluetooth.Device) => act(d, t('Connecting…'), () => bt.Connect(d.path), t('{name} connected', { name: d.name }));
  const disconnect = (d: bluetooth.Device) => act(d, t('Disconnecting…'), () => bt.Disconnect(d.path));
  const pair = (d: bluetooth.Device) => act(d, t('Pairing…'), () => bt.Pair(d.path), t('{name} paired', { name: d.name }));
  const toggleTrust = (d: bluetooth.Device) => act(d, '', () => bt.SetTrusted(d.path, !d.trusted));

  async function remove(d: bluetooth.Device) {
    confirmRemove = null;
    await act(d, t('Removing…'), () => bt.Remove(d.path), t('{name} removed', { name: d.name }));
  }

  async function togglePower() {
    if (!adapter) return;
    adapterBusy = true;
    await run(() => bt.SetPowered(adapter.path, !adapter.powered));
    adapterBusy = false;
  }

  async function toggleScan() {
    if (!adapter) return;
    adapterBusy = true;
    await run(() => (adapter.discovering ? bt.StopDiscovery(adapter.path) : bt.StartDiscovery(adapter.path)));
    adapterBusy = false;
  }

  function signal(rssi: number | null): string {
    if (rssi === null) return '';
    if (rssi >= -60) return t('Strong signal');
    if (rssi >= -75) return t('Fair signal');
    return t('Weak signal');
  }
</script>

{#snippet deviceRow(d: bluetooth.Device)}
  {@const bat = batteryOf(d)}
  <div class="row device">
    <button class="open" onclick={() => (selected = d.path)} title={t('View details for {name}', { name: d.name })}>
    <div class="row-icon" class:on={d.connected}><Icon name={bluezIcon(d.icon)} /></div>
    <div class="row-main">
      <div class="row-title">{d.name}</div>
      <div class="row-sub">
        {#if busy[d.path]}
          <span class="badge accent"><Icon name="loader" size={12} class="spin" />{busy[d.path]}</span>
        {:else if d.connected}
          <span class="badge ok">{t('Connected')}</span>
        {/if}
        {#if bat !== null}
          <span class="badge" class:danger={bat <= 15} class:warn={bat > 15 && bat <= 30}>
            <Icon name="battery" size={12} />{bat}%
          </span>
        {/if}
        {#if d.trusted}<span class="faint" title={t('Allowed to connect automatically')}>{t('Trusted')}</span>{/if}
        {#if d.blocked}<span class="badge danger">{t('Blocked')}</span>{/if}
        {#if !d.paired && d.rssi !== null}<span class="faint">{signal(d.rssi)} ({d.rssi} dBm)</span>{/if}
        <span class="mono faint">{d.address}</span>
      </div>
    </div>
    </button>

    <div class="row-actions">
      {#if confirmRemove === d.path}
        <span class="muted">{t('Remove pairing?')}</span>
        <button class="btn" onclick={() => (confirmRemove = null)}>{t('Cancel')}</button>
        <button class="btn danger" onclick={() => remove(d)}>{t('Remove')}</button>
      {:else}
        {#if d.paired}
          <button
            class="btn ghost icon-only"
            class:trusted={d.trusted}
            title={d.trusted ? t('Revoke trusted status') : t('Mark as trusted (connects automatically)')}
            disabled={!!busy[d.path]}
            onclick={() => toggleTrust(d)}
          >
            <Icon name="shield" size={17} />
          </button>
          <button
            class="btn ghost icon-only"
            title={t('Remove pairing')}
            disabled={!!busy[d.path]}
            onclick={() => (confirmRemove = d.path)}
          >
            <Icon name="trash" size={17} />
          </button>
        {/if}

        {#if d.connected}
          <button class="btn" disabled={!!busy[d.path]} onclick={() => disconnect(d)}>
            <Icon name="unlink" size={16} />{t('Disconnect')}
          </button>
        {:else if d.paired}
          <button class="btn primary" disabled={!!busy[d.path] || !adapter?.powered} onclick={() => connect(d)}>
            <Icon name="link" size={16} />{t('Connect')}
          </button>
        {:else}
          <button class="btn primary" disabled={!!busy[d.path] || !adapter?.powered} onclick={() => pair(d)}>
            {t('Pair')}
          </button>
        {/if}
      {/if}
    </div>
  </div>
{/snippet}

{#if selectedDevice}
  <BluetoothDetail device={selectedDevice} {adapter} onBack={() => (selected = null)} />
{:else if !bs}
  <div class="empty">{t('Loading…')}</div>
{:else if !bs.available}
  <div class="notice glass danger"><Icon name="alert" />{tr(bs.error)}</div>
{:else if !adapter}
  <div class="notice glass"><Icon name="info" />{t('No Bluetooth adapter detected.')}</div>
{:else}
  <div class="card adapter">
    <div class="row">
      <div class="row-icon" class:on={adapter.powered}><Icon name="bluetooth" /></div>
      <div class="row-main">
        <div class="row-title">{adapter.name}</div>
        <div class="row-sub">
          <span>{adapter.powered ? t('Bluetooth is on') : t('Bluetooth is off')}</span>
          <span class="mono faint">{adapter.address}</span>
        </div>
      </div>
      <div class="row-actions">
        <button class="btn" disabled={!adapter.powered || adapterBusy} onclick={toggleScan}>
          {#if adapter.discovering}
            <Icon name="loader" size={16} class="spin" />{t('Stop scanning')}
          {:else}
            <Icon name="search" size={16} />{t('Scan for devices')}
          {/if}
        </button>
        <button
          class="switch"
          role="switch"
          aria-checked={adapter.powered}
          aria-label="Bluetooth"
          disabled={adapterBusy}
          onclick={togglePower}
        ></button>
      </div>
    </div>
  </div>

  {#if !adapter.powered}
    <div class="notice glass" style="margin-top: 14px">
      <Icon name="power" />{t('Turn on Bluetooth to connect devices.')}
    </div>
  {/if}

  <div class="section-title">{t('Connected')}</div>
  <div class="card list">
    {#each connected as d (d.path)}
      {@render deviceRow(d)}
    {:else}
      <div class="empty">{t('No connected devices.')}</div>
    {/each}
  </div>

  {#if saved.length}
    <div class="section-title">{t('Saved')}</div>
    <div class="card list">
      {#each saved as d (d.path)}
        {@render deviceRow(d)}
      {/each}
    </div>
  {/if}

  {#if adapter.discovering || found.length}
    <div class="section-title">
      {t('Found')}
      {#if adapter.discovering}<Icon name="loader" size={13} class="spin" />{/if}
    </div>
    <div class="card list">
      {#each found as d (d.path)}
        {@render deviceRow(d)}
      {:else}
        <div class="empty">
          {t('Searching for nearby devices… Make sure the device is in pairing mode.')}
        </div>
      {/each}
    </div>
  {/if}
{/if}

<style>
  .device {
    padding: 0 16px 0 0;
  }
  .open {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 16px;
    min-height: 60px;
    border: none;
    background: transparent;
    text-align: left;
  }
  .open:hover .row-title {
    color: var(--accent);
  }
  .adapter .row {
    min-height: 68px;
  }
  .trusted {
    color: var(--accent);
  }
</style>
