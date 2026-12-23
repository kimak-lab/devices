<script lang="ts">
  import Icon from '../lib/Icon.svelte';
  import Meter from '../lib/Meter.svelte';
  import { kindIcon, kindLabel, stateLabel, timeText } from '../lib/battery';
  import { batteryLevel } from '../lib/bt';
  import { app } from '../lib/store.svelte';
  import { ago } from '../lib/time';

  const st = $derived(app.power);
  const laptop = $derived((st?.batteries ?? []).filter((b) => b.powerSupply));
  const peripherals = $derived((st?.batteries ?? []).filter((b) => !b.powerSupply));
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
