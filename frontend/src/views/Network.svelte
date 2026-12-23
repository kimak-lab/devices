<script lang="ts">
  import { untrack } from 'svelte';
  import * as network from '../../bindings/devices/internal/network';
  import Icon from '../lib/Icon.svelte';
  import WifiPasswordDialog from '../lib/WifiPasswordDialog.svelte';
  import { signal, speed, status } from '../lib/network';
  import { app, run } from '../lib/store.svelte';
  import { t, tr } from '../lib/i18n.svelte';

  const net = network.Service;
  const SCAN_TIMEOUT = 15_000;

  // Label of the action in progress, by device path.
  let busy = $state<Record<string, string>>({});
  let expanded = $state<Record<string, boolean>>({});
  let confirmForget = $state<string | null>(null);
  let radioBusy = $state(false);
  // By device path, the lastScan value that a running scan will replace.
  let scanning = $state<Record<string, number>>({});
  // The network whose password is being asked for.
  let prompt = $state<{ devicePath: string; target: network.Network } | null>(null);

  const st = $derived(app.network);
  const devices = $derived(st?.devices ?? []);
  const wifi = $derived(devices.filter((d) => d.kind === 'wifi'));
  const wired = $derived(devices.filter((d) => d.kind === 'ethernet'));
  const wifiOn = $derived(!!st?.wifiEnabled && !!st?.wifiHardwareEnabled);
  const anyScanning = $derived(wifi.some(isScanning));

  const networksOf = (d: network.Device) => d.networks ?? [];
  const keyOf = (d: network.Device, n: network.Network) => `${d.path} ${n.security} ${n.ssid}`;

  function isScanning(d: network.Device) {
    return scanning[d.path] === d.lastScan;
  }

  async function scan(d: network.Device) {
    const before = d.lastScan;
    scanning[d.path] = before;
    setTimeout(() => {
      if (scanning[d.path] === before) delete scanning[d.path];
    }, SCAN_TIMEOUT);
    await run(() => net.Scan(d.path));
  }

  // Scan once when the tab opens.
  let scanned = false;
  $effect(() => {
    if (scanned || !wifiOn || !wifi.length) return;
    scanned = true;
    untrack(() => wifi.forEach(scan));
  });

  async function act(d: network.Device, label: string, fn: () => Promise<void>, ok?: string) {
    busy[d.path] = label;
    try {
      await run(fn, ok);
    } finally {
      delete busy[d.path];
    }
  }

  function connect(d: network.Device, n: network.Network) {
    if (!n.saved && (n.security === 'wpa-psk' || n.security === 'sae')) {
      prompt = { devicePath: d.path, target: n };
      return;
    }
    act(d, t('Connecting…'), () => net.Connect(d.path, n.apPath, ''), t('Connected to {name}', { name: n.ssid }));
  }

  // Stops a connection in progress, whether this app or NetworkManager started it.
  function stop(d: network.Device) {
    if (busy[d.path]) run(() => net.CancelConnect(d.path));
    else act(d, t('Disconnecting…'), () => net.Disconnect(d.path));
  }

  async function forget(d: network.Device, n: network.Network) {
    confirmForget = null;
    await act(d, t('Forgetting…'), () => net.Forget(n.apPath), t('{name} forgotten', { name: n.ssid }));
  }

  async function toggleWifi() {
    const enabled = !st?.wifiEnabled;
    radioBusy = true;
    await run(() => net.SetWifiEnabled(enabled));
    radioBusy = false;
  }

  const securityLabel = $derived<Record<string, string>>({
    open: t('Open'),
    owe: t('Open, encrypted'),
    wep: 'WEP',
    'wpa-psk': 'WPA',
    sae: 'WPA3',
    enterprise: t('Enterprise'),
  });

  // New WEP and Enterprise networks need settings that this app does not ask for.
  const canJoin = (n: network.Network) => n.saved || (n.security !== 'wep' && n.security !== 'enterprise');

  function band(mhz: number): string {
    if (mhz >= 5925) return '6 GHz';
    if (mhz >= 4900) return '5 GHz';
    return '2.4 GHz';
  }
</script>

{#snippet forgetConfirm(d: network.Device, n: network.Network)}
  <span class="muted">{t('Forget network?')}</span>
  <button class="btn" onclick={() => (confirmForget = null)}>{t('Cancel')}</button>
  <button class="btn danger" onclick={() => forget(d, n)}>{t('Forget')}</button>
{/snippet}

{#snippet forgetButton(d: network.Device, n: network.Network)}
  <button
    class="btn ghost icon-only"
    title={t('Forget network')}
    aria-label={t('Forget {name}', { name: n.ssid })}
    disabled={!!busy[d.path]}
    onclick={() => (confirmForget = keyOf(d, n))}
  >
    <Icon name="trash" size={17} />
  </button>
{/snippet}

{#snippet adapterRow(d: network.Device)}
  {@const active = networksOf(d).find((n) => n.active)}
  {@const connected = d.state === 'connected'}
  <div class="item">
    <div class="row adapter-row">
      <button class="open" onclick={() => (expanded[d.path] = !expanded[d.path])} aria-expanded={!!expanded[d.path]}>
        <div class="row-icon" class:on={connected}><Icon name={d.kind === 'wifi' ? 'wifi' : 'ethernet'} /></div>
        <div class="row-main">
          <div class="row-title">{(active?.ssid ?? d.connectionName) || d.interface}</div>
          <div class="row-sub">
            {#if busy[d.path]}
              <span class="badge accent"><Icon name="loader" size={12} class="spin" />{busy[d.path]}</span>
            {:else}
              <span class="badge" class:ok={connected} class:accent={d.state === 'connecting'}>{status(d)}</span>
            {/if}
            {#if active}
              <span class="faint">{signal(active.strength)} ({active.strength}%)</span>
              <span class="faint">{band(active.frequency)}</span>
            {/if}
            {#if connected && d.speedMbps}<span class="faint">{speed(d.speedMbps)}</span>{/if}
            <span class="mono faint">{d.interface}</span>
          </div>
        </div>
        <span class="chev" class:rotated={expanded[d.path]}><Icon name="chevron" size={16} /></span>
      </button>

      <div class="row-actions">
        {#if active && confirmForget === keyOf(d, active)}
          {@render forgetConfirm(d, active)}
        {:else}
          {#if connected && active?.saved}
            {@render forgetButton(d, active)}
          {/if}
          {#if d.state === 'connecting'}
            <button class="btn" onclick={() => stop(d)}>{t('Cancel')}</button>
          {:else if connected}
            <button class="btn" disabled={!!busy[d.path]} onclick={() => stop(d)}>
              <Icon name="unlink" size={16} />{t('Disconnect')}
            </button>
          {:else if d.kind === 'ethernet' && d.state === 'disconnected'}
            <button
              class="btn primary"
              disabled={!!busy[d.path]}
              onclick={() => act(d, t('Connecting…'), () => net.ActivateDevice(d.path))}
            >
              <Icon name="link" size={16} />{t('Connect')}
            </button>
          {/if}
        {/if}
      </div>
    </div>

    {#if expanded[d.path]}
      <dl class="facts details">
        {#if d.ipv4?.length}<div><dt>IPv4</dt><dd class="mono">{d.ipv4.join(', ')}</dd></div>{/if}
        {#if d.ipv6?.length}<div><dt>IPv6</dt><dd class="mono">{d.ipv6.join(', ')}</dd></div>{/if}
        {#if d.gateway}<div><dt>{t('Gateway')}</dt><dd class="mono">{d.gateway}</dd></div>{/if}
        {#if d.dns?.length}<div><dt>DNS</dt><dd class="mono">{d.dns.join(', ')}</dd></div>{/if}
        {#if d.hwAddress}<div><dt>{t('MAC address')}</dt><dd class="mono">{d.hwAddress}</dd></div>{/if}
        {#if d.speedMbps}<div><dt>{t('Link speed')}</dt><dd>{speed(d.speedMbps)}</dd></div>{/if}
        {#if d.connectionName}<div><dt>{t('Profile')}</dt><dd>{d.connectionName}</dd></div>{/if}
        <div><dt>{t('Interface')}</dt><dd class="mono">{d.interface}</dd></div>
        {#if d.driver}<div><dt>{t('Driver')}</dt><dd class="mono">{d.driver}</dd></div>{/if}
      </dl>
    {/if}
  </div>
{/snippet}

{#snippet networkRow(d: network.Device, n: network.Network)}
  <div class="row">
    <div class="row-icon"><Icon name="wifi" /></div>
    <div class="row-main">
      <div class="row-title">{n.ssid}</div>
      <div class="row-sub">
        <span class="security">
          {#if n.security !== 'open'}<Icon name="lock" size={12} />{/if}{securityLabel[n.security]}
        </span>
        <span class="faint">{signal(n.strength)} ({n.strength}%)</span>
        <span class="faint">{band(n.frequency)}</span>
        {#if !canJoin(n)}<span class="faint">{t('Set up in system settings first')}</span>{/if}
      </div>
    </div>
    <div class="row-actions">
      {#if confirmForget === keyOf(d, n)}
        {@render forgetConfirm(d, n)}
      {:else}
        {#if n.saved}
          {@render forgetButton(d, n)}
        {/if}
        <button class="btn primary" disabled={!!busy[d.path] || !canJoin(n)} onclick={() => connect(d, n)}>
          {t('Connect')}
        </button>
      {/if}
    </div>
  </div>
{/snippet}

{#if !st}
  <div class="empty">{t('Loading…')}</div>
{:else if !st.available}
  <div class="notice glass danger"><Icon name="alert" />{tr(st.error)}</div>
{:else if !devices.length}
  <div class="notice glass"><Icon name="info" />{t('No Ethernet or Wi-Fi adapter detected.')}</div>
{:else}
  {#if wifi.length}
    <div class="card radio">
      <div class="row">
        <div class="row-icon" class:on={wifiOn}><Icon name="wifi" /></div>
        <div class="row-main">
          <div class="row-title">Wi-Fi</div>
          <div class="row-sub">{wifiOn ? t('Wi-Fi is on') : t('Wi-Fi is off')}</div>
        </div>
        <div class="row-actions">
          <button class="btn" disabled={!wifiOn || anyScanning} onclick={() => wifi.forEach(scan)}>
            {#if anyScanning}
              <Icon name="loader" size={16} class="spin" />{t('Scanning…')}
            {:else}
              <Icon name="search" size={16} />{t('Scan for networks')}
            {/if}
          </button>
          <button
            class="switch"
            role="switch"
            aria-checked={st.wifiEnabled}
            aria-label="Wi-Fi"
            disabled={radioBusy || !st.wifiHardwareEnabled}
            onclick={toggleWifi}
          ></button>
        </div>
      </div>
    </div>

    {#if !st.wifiHardwareEnabled}
      <div class="notice glass gap"><Icon name="power" />{t('Wi-Fi is blocked by a hardware switch or key on this laptop.')}</div>
    {:else if !st.wifiEnabled}
      <div class="notice glass gap"><Icon name="power" />{t('Turn on Wi-Fi to see networks.')}</div>
    {/if}
  {/if}

  {#if wifiOn}
    {#each wifi as d (d.path)}
      {@const others = networksOf(d).filter((n) => !n.active)}
      {@const saved = others.filter((n) => n.saved)}
      {@const available = others.filter((n) => !n.saved)}

      <div class="section-title">
        {d.state === 'connected' ? t('Connected') : t('Adapter')}{wifi.length > 1 ? ` · ${d.interface}` : ''}
      </div>
      <div class="card list">{@render adapterRow(d)}</div>

      {#if saved.length}
        <div class="section-title">{t('Saved')}</div>
        <div class="card list">
          {#each saved as n (keyOf(d, n))}
            {@render networkRow(d, n)}
          {/each}
        </div>
      {/if}

      <div class="section-title">
        {t('Available')}
        {#if isScanning(d)}<Icon name="loader" size={13} class="spin" />{/if}
      </div>
      <div class="card list">
        {#each available as n (keyOf(d, n))}
          {@render networkRow(d, n)}
        {:else}
          <div class="empty">{isScanning(d) ? t('Searching for networks…') : t('No other networks found.')}</div>
        {/each}
      </div>
    {/each}
  {/if}

  {#if wired.length}
    <div class="section-title">Ethernet</div>
    <div class="card list">
      {#each wired as d (d.path)}
        {@render adapterRow(d)}
      {/each}
    </div>
  {/if}
{/if}

{#if prompt}
  <WifiPasswordDialog devicePath={prompt.devicePath} target={prompt.target} onClose={() => (prompt = null)} />
{/if}

<style>
  .radio .row {
    min-height: 68px;
  }
  .gap {
    margin-top: 14px;
  }
  .list > .item + .item {
    border-top: 1px solid var(--border);
  }
  .adapter-row {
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
  .chev {
    display: grid;
    color: var(--text-3);
    transition: transform 0.15s;
  }
  .chev.rotated {
    transform: rotate(180deg);
  }
  .details {
    --label-width: 110px;
    padding: 2px 16px 14px 64px;
  }
  .security {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
</style>
