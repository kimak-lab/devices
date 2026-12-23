<script lang="ts">
  import * as power from '../../bindings/devices/internal/power';
  import Icon, { type IconName } from '../lib/Icon.svelte';
  import Meter from '../lib/Meter.svelte';
  import { batteryLevel } from '../lib/bt';
  import { app } from '../lib/store.svelte';

  const st = $derived(app.power);
  const laptop = $derived(st?.batteries.filter((b) => b.powerSupply) ?? []);
  const peripherals = $derived(st?.batteries.filter((b) => !b.powerSupply) ?? []);

  const stateLabel: Record<string, string> = {
    charging: 'Charging',
    discharging: 'In use',
    'fully-charged': 'Fully charged',
    empty: 'Empty',
    'pending-charge': 'Waiting to charge',
    'pending-discharge': 'Pending',
    unknown: '',
  };

  const kindIcon: Record<string, IconName> = {
    keyboard: 'keyboard',
    mouse: 'mouse',
    touchpad: 'mouse',
    headset: 'headphones',
    headphones: 'headphones',
    speakers: 'speaker',
    'other-audio': 'speaker',
    phone: 'phone',
    tablet: 'phone',
    'gaming-input': 'gamepad',
    battery: 'laptop',
  };

  const kindLabel: Record<string, string> = {
    keyboard: 'Keyboard',
    mouse: 'Mouse',
    touchpad: 'Touchpad',
    headset: 'Headset',
    headphones: 'Headphone',
    speakers: 'Speaker',
    phone: 'Phone',
    tablet: 'Tablet',
    'gaming-input': 'Game controller',
    pen: 'Stylus',
  };

  function duration(sec: number): string {
    if (!sec) return '';
    const h = Math.floor(sec / 3600);
    const m = Math.round((sec % 3600) / 60);
    if (h === 0) return `${m} min`;
    return m ? `${h} h ${m} min` : `${h} h`;
  }

  function timeText(b: power.Battery): string {
    if (b.state === 'charging' && b.timeToFull) return `Full in ${duration(b.timeToFull)}`;
    if (b.state === 'discharging' && b.timeToEmpty) return `${duration(b.timeToEmpty)} remaining`;
    return '';
  }

  function ago(ts: number): string {
    if (!ts) return '';
    const s = Math.max(0, Math.round(Date.now() / 1000 - ts));
    if (s < 60) return 'just now';
    if (s < 3600) return `${Math.floor(s / 60)} min ago`;
    return `${Math.floor(s / 3600)} h ago`;
  }
</script>

{#if !st}
  <div class="empty">Loading…</div>
{:else if !st.available}
  <div class="notice glass danger"><Icon name="alert" />{st.error}</div>
{:else}
  {#each laptop as b (b.path)}
    {@const pct = Math.round(b.percentage)}
    <div class="card hero">
      <div class="hero-top">
        <div class="row-icon on"><Icon name="laptop" /></div>
        <div class="row-main">
          <div class="row-title">{b.model === 'Primary' ? 'Laptop battery' : b.model}</div>
          <div class="row-sub">
            <span class="status">
              {#if b.state === 'charging'}<Icon name="zap" size={13} />{/if}
              {stateLabel[b.state] ?? b.state}
            </span>
            {#if st.onAc}<span class="badge"><Icon name="plug" size={12} />Adapter plugged in</span>{/if}
          </div>
        </div>
        <div class="big {batteryLevel(pct)}">{pct}<span>%</span></div>
      </div>
      <Meter value={pct} height={10} />
      <div class="stats">
        {#if timeText(b)}<div><span class="faint">Estimate</span>{timeText(b)}</div>{/if}
        {#if b.energyRate}<div><span class="faint">Power</span>{b.energyRate.toFixed(1)} W</div>{/if}
        {#if b.capacity}<div><span class="faint">Health</span>{Math.round(b.capacity)}% of design capacity</div>{/if}
        {#if b.vendor}<div><span class="faint">Manufacturer</span>{b.vendor}</div>{/if}
      </div>
    </div>
  {/each}

  <div class="section-title">Peripherals</div>
  <div class="card list">
    {#each peripherals as b (b.path)}
      {@const pct = Math.round(b.percentage)}
      <div class="row">
        <div class="row-icon"><Icon name={kindIcon[b.kind] ?? 'battery'} /></div>
        <div class="row-main">
          <div class="row-title">{b.model}</div>
          <div class="row-sub">
            <span>{kindLabel[b.kind] ?? b.kind}</span>
            {#if stateLabel[b.state]}<span>{stateLabel[b.state]}</span>{/if}
            {#if b.updatedAt}<span class="faint">Updated {ago(b.updatedAt)}</span>{/if}
          </div>
        </div>
        <div class="side">
          <div class="pct {batteryLevel(pct)}">{pct}%</div>
          <Meter value={pct} />
        </div>
      </div>
    {:else}
      <div class="empty">No peripherals are reporting a battery level.</div>
    {/each}
  </div>

  <div class="notice glass" style="margin-top: 14px">
    <Icon name="info" />
    <span>
      Devices not listed here have not reported their battery to the system. For Bluetooth
      headsets, battery reporting over the HFP profile is usually only available after the BlueZ
      <span class="mono">Experimental</span> feature is enabled in
      <span class="mono">/etc/bluetooth/main.conf</span>.
    </span>
  </div>
{/if}

<style>
  .hero {
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .hero-top {
    display: flex;
    gap: 12px;
    align-items: center;
  }
  .status {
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
  .stats {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 28px;
    font-size: 13px;
  }
  .stats div {
    display: flex;
    flex-direction: column;
  }
  .stats .faint {
    font-size: 11.5px;
  }
  .side {
    width: 120px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    align-items: flex-end;
  }
  .pct {
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
</style>
