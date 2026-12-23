<script lang="ts">
  import * as usb from '../../bindings/devices/internal/usb';
  import Icon, { type IconName } from '../lib/Icon.svelte';
  import { app } from '../lib/store.svelte';

  let showHubs = $state(false);
  let expanded = $state<Record<string, boolean>>({});

  const st = $derived(app.usb);
  const devices = $derived((st?.devices ?? []).filter((d) => showHubs || !d.isHub));
  const hubCount = $derived((st?.devices ?? []).filter((d) => d.isHub).length);

  const classIcon: Record<string, IconName> = {
    HID: 'keyboard',
    Audio: 'speaker',
    Video: 'video',
    Storage: 'drive',
    Hub: 'hub',
    Wireless: 'wifi',
    Printer: 'printer',
    Communications: 'phone',
    Imaging: 'video',
  };

  function iconFor(d: usb.Device): IconName {
    // HID covers keyboards, mice, and gamepads, so guess from the product name.
    if (d.class === 'HID' && /mouse/i.test(d.product)) return 'mouse';
    if (d.class === 'HID' && /(game|pad|controller|joystick)/i.test(d.product)) return 'gamepad';
    if (d.class === 'Wireless' && d.interfaces.some((i) => i.driver === 'btusb')) return 'bluetooth';
    return classIcon[d.class] ?? 'usb';
  }

  function speed(mbps: number): string {
    if (mbps >= 20000) return `USB 3.2 (${mbps / 1000} Gbps)`;
    if (mbps >= 10000) return 'USB 3.1 (10 Gbps)';
    if (mbps >= 5000) return 'USB 3.0 (5 Gbps)';
    if (mbps >= 480) return 'USB 2.0 (480 Mbps)';
    if (mbps >= 12) return 'Full speed (12 Mbps)';
    if (mbps > 0) return 'Low speed (1.5 Mbps)';
    return '';
  }

  function drivers(d: usb.Device): string {
    return [...new Set(d.interfaces.map((i) => i.driver).filter(Boolean))].join(', ');
  }
</script>

{#if !st}
  <div class="empty">Loading…</div>
{:else if st.error}
  <div class="notice danger"><Icon name="alert" />{st.error}</div>
{:else}
  <div class="toolbar">
    <span class="badge" class:ok={st.live} title={st.live ? 'Updated live via kernel uevents' : 'Updated every 3 seconds'}>
      <span class="dot"></span>{st.live ? 'Live' : 'Polling'}
    </span>
    <span class="muted">{devices.length} {devices.length === 1 ? 'device' : 'devices'}</span>
    <span class="spacer"></span>
    <label class="toggle">
      <button
        class="switch"
        role="switch"
        aria-checked={showHubs}
        aria-label="Show hubs"
        onclick={() => (showHubs = !showHubs)}
      ></button>
      Show hubs ({hubCount})
    </label>
  </div>

  <div class="card list">
    {#each devices as d (d.id)}
      <div class="item" class:nested={!d.isRootHub && showHubs}>
        <button class="row" onclick={() => (expanded[d.id] = !expanded[d.id])} aria-expanded={!!expanded[d.id]}>
          <div class="row-icon" class:on={!d.isHub}><Icon name={iconFor(d)} /></div>
          <div class="row-main">
            <div class="row-title">{d.product}</div>
            <div class="row-sub">
              {#if d.manufacturer}<span>{d.manufacturer}</span>{/if}
              <span class="badge">{d.class || 'Unknown'}</span>
              {#if speed(d.speedMbps)}<span class="faint">{speed(d.speedMbps)}</span>{/if}
            </div>
          </div>
          <span class="mono faint">{d.vendorId}:{d.productId}</span>
          <span class="chev" class:open={expanded[d.id]}><Icon name="chevron" size={16} /></span>
        </button>
        {#if expanded[d.id]}
          <dl class="details">
            <div><dt>Location</dt><dd class="mono">Bus {d.bus} · Port {d.id} · Address {d.address}</dd></div>
            <div><dt>USB version</dt><dd>{d.usbVersion || '–'}</dd></div>
            {#if d.serial}<div><dt>Serial</dt><dd class="mono">{d.serial}</dd></div>{/if}
            {#if d.maxPowerMa}<div><dt>Max power</dt><dd>{d.maxPowerMa} mA</dd></div>{/if}
            {#if d.removable && d.removable !== 'unknown'}
              <div><dt>Port</dt><dd>{d.removable === 'removable' ? 'External (removable)' : 'Internal'}</dd></div>
            {/if}
            {#if drivers(d)}<div><dt>Driver</dt><dd class="mono">{drivers(d)}</dd></div>{/if}
            {#if d.interfaces.length}
              <div>
                <dt>Interface</dt>
                <dd>
                  {#each d.interfaces as i (i.number)}
                    <span class="iface"><span class="mono">{i.number}</span> {i.class}{i.driver ? '' : ' (no driver)'}</span>
                  {/each}
                </dd>
              </div>
            {/if}
          </dl>
        {/if}
      </div>
    {:else}
      <div class="empty">No USB devices plugged in.</div>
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
  .item:first-child .row {
    border-radius: var(--radius) var(--radius) 0 0;
  }
  .item:last-child .row:not([aria-expanded='true']) {
    border-radius: 0 0 var(--radius) var(--radius);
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
    margin: 0;
    padding: 2px 16px 14px 64px;
    display: grid;
    gap: 6px;
    font-size: 13px;
  }
  .details div {
    display: grid;
    grid-template-columns: 110px 1fr;
    gap: 12px;
  }
  dt {
    color: var(--text-3);
  }
  dd {
    margin: 0;
    user-select: text;
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
  }
  .iface {
    white-space: nowrap;
  }
</style>
