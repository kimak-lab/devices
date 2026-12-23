<script lang="ts">
  import * as usb from '../../bindings/devices/internal/usb';
  import Icon from '../lib/Icon.svelte';
  import { app } from '../lib/store.svelte';
  import { usbIcon } from '../lib/usb';
  import { t, tr } from '../lib/i18n.svelte';

  let showHubs = $state(false);
  let expanded = $state<Record<string, boolean>>({});

  const st = $derived(app.usb);
  const devices = $derived((st?.devices ?? []).filter((d) => showHubs || !d.isHub));
  const hubCount = $derived((st?.devices ?? []).filter((d) => d.isHub).length);

  function speed(mbps: number): string {
    if (mbps >= 20000) return `USB 3.2 (${mbps / 1000} Gbps)`;
    if (mbps >= 10000) return 'USB 3.1 (10 Gbps)';
    if (mbps >= 5000) return 'USB 3.0 (5 Gbps)';
    if (mbps >= 480) return 'USB 2.0 (480 Mbps)';
    if (mbps >= 12) return t('Full speed (12 Mbps)');
    if (mbps > 0) return t('Low speed (1.5 Mbps)');
    return '';
  }

  function drivers(d: usb.Device): string {
    return [...new Set((d.interfaces ?? []).map((i) => i.driver).filter(Boolean))].join(', ');
  }
</script>

{#if !st}
  <div class="empty">{t('Loading…')}</div>
{:else if st.error}
  <div class="notice glass danger"><Icon name="alert" />{tr(st.error)}</div>
{:else}
  <div class="toolbar">
    <span class="badge" class:ok={st.live} title={st.live ? t('Updated live via kernel uevents') : t('Updated every 3 seconds')}>
      <span class="dot"></span>{st.live ? t('Live') : t('Polling')}
    </span>
    <span class="muted">{t(devices.length === 1 ? '{n} device' : '{n} devices', { n: devices.length })}</span>
    <span class="spacer"></span>
    <label class="toggle">
      <button
        class="switch"
        role="switch"
        aria-checked={showHubs}
        aria-label={t('Show hubs')}
        onclick={() => (showHubs = !showHubs)}
      ></button>
      {t('Show hubs ({n})', { n: hubCount })}
    </label>
  </div>

  <div class="card list">
    {#each devices as d (d.id)}
      <div class="item" class:nested={!d.isRootHub && showHubs}>
        <button class="row" onclick={() => (expanded[d.id] = !expanded[d.id])} aria-expanded={!!expanded[d.id]}>
          <div class="row-icon" class:on={!d.isHub}><Icon name={usbIcon(d)} /></div>
          <div class="row-main">
            <div class="row-title">{d.product}</div>
            <div class="row-sub">
              {#if d.manufacturer}<span>{d.manufacturer}</span>{/if}
              <span class="badge">{d.class || t('Unknown')}</span>
              {#if speed(d.speedMbps)}<span class="faint">{speed(d.speedMbps)}</span>{/if}
            </div>
          </div>
          <span class="mono faint">{d.vendorId}:{d.productId}</span>
          <span class="chev" class:open={expanded[d.id]}><Icon name="chevron" size={16} /></span>
        </button>
        {#if expanded[d.id]}
          <dl class="facts details">
            <div><dt>{t('Location')}</dt><dd class="mono">{t('Bus {bus} · Port {port} · Address {address}', { bus: d.bus, port: d.id, address: d.address })}</dd></div>
            <div><dt>{t('USB version')}</dt><dd>{d.usbVersion || '–'}</dd></div>
            {#if d.serial}<div><dt>{t('Serial')}</dt><dd class="mono">{d.serial}</dd></div>{/if}
            {#if d.maxPowerMa}<div><dt>{t('Max power')}</dt><dd>{d.maxPowerMa} mA</dd></div>{/if}
            {#if d.removable && d.removable !== 'unknown'}
              <div><dt>{t('Port')}</dt><dd>{d.removable === 'removable' ? t('External (removable)') : t('Internal')}</dd></div>
            {/if}
            {#if drivers(d)}<div><dt>{t('Driver')}</dt><dd class="mono">{drivers(d)}</dd></div>{/if}
            {#if d.interfaces?.length}
              <div>
                <dt>{t('Interface')}</dt>
                <dd>
                  {#each d.interfaces as i (i.number)}
                    <span class="iface"><span class="mono">{i.number}</span> {i.class}{i.driver ? '' : ` ${t('(no driver)')}`}</span>
                  {/each}
                </dd>
              </div>
            {/if}
          </dl>
        {/if}
      </div>
    {:else}
      <div class="empty">{t('No USB devices plugged in.')}</div>
    {/each}
  </div>
{/if}

<style>
  .toolbar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 12px;
  }
  .spacer {
    flex: 1;
  }
  .toggle {
    display: flex;
    gap: 8px;
    align-items: center;
    color: var(--text-2);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
  }
  .list > .item + .item {
    border-top: 1px solid var(--border);
  }
  .row {
    width: 100%;
    border: none;
    background: transparent;
    text-align: left;
  }
  .row:hover {
    background: var(--surface-2);
  }
  .nested .row {
    padding-left: 34px;
  }
  .chev {
    color: var(--text-3);
    transition: transform 0.15s;
    display: grid;
  }
  .chev.open {
    transform: rotate(180deg);
  }
  .details {
    --label-width: 110px;
    padding: 2px 16px 14px 64px;
  }
  .iface {
    white-space: nowrap;
  }
</style>
