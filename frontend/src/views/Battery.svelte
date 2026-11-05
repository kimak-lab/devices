<script lang="ts">
  import * as power from '../../bindings/devices/internal/power';
  import Icon, { type IconName } from '../lib/Icon.svelte';
  import { app } from '../lib/store.svelte';

  const st = $derived(app.power);
  const laptop = $derived(st?.batteries.filter((b) => b.powerSupply) ?? []);
  const peripherals = $derived(st?.batteries.filter((b) => !b.powerSupply) ?? []);

  const stateLabel: Record<string, string> = {
    charging: 'Mengisi daya',
    discharging: 'Sedang dipakai',
    'fully-charged': 'Terisi penuh',
    empty: 'Habis',
    'pending-charge': 'Menunggu pengisian',
    'pending-discharge': 'Menunggu',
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
    phone: 'Ponsel',
    tablet: 'Tablet',
    'gaming-input': 'Kontroler game',
    pen: 'Stylus',
  };

  function level(p: number): 'danger' | 'warn' | 'ok' {
    if (p <= 15) return 'danger';
    if (p <= 30) return 'warn';
    return 'ok';
  }

  function duration(sec: number): string {
    if (!sec) return '';
    const h = Math.floor(sec / 3600);
    const m = Math.round((sec % 3600) / 60);
    if (h === 0) return `${m} menit`;
    return m ? `${h} jam ${m} menit` : `${h} jam`;
  }

  function timeText(b: power.Battery): string {
    if (b.state === 'charging' && b.timeToFull) return `Penuh dalam ${duration(b.timeToFull)}`;
    if (b.state === 'discharging' && b.timeToEmpty) return `Sisa ${duration(b.timeToEmpty)}`;
    return '';
  }

  function ago(ts: number): string {
    if (!ts) return '';
    const s = Math.max(0, Math.round(Date.now() / 1000 - ts));
    if (s < 60) return 'baru saja';
    if (s < 3600) return `${Math.floor(s / 60)} menit lalu`;
    return `${Math.floor(s / 3600)} jam lalu`;
  }
</script>

{#snippet meter(b: power.Battery)}
  {@const pct = Math.round(b.percentage)}
  <div class="meter" role="meter" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100} aria-label="Level baterai">
    <div class="fill {level(pct)}" style="width: {pct}%"></div>
  </div>
{/snippet}

{#if !st}
  <div class="empty">Memuat…</div>
{:else if !st.available}
  <div class="notice danger"><Icon name="alert" />{st.error}</div>
{:else}
  {#each laptop as b (b.path)}
    {@const pct = Math.round(b.percentage)}
    <div class="card hero">
      <div class="hero-top">
        <div class="row-icon on"><Icon name="laptop" /></div>
        <div class="row-main">
          <div class="row-title">{b.model === 'Primary' ? 'Baterai laptop' : b.model}</div>
          <div class="row-sub">
            <span class="status">
              {#if b.state === 'charging'}<Icon name="zap" size={13} />{/if}
              {stateLabel[b.state] ?? b.state}
            </span>
            {#if st.onAc}<span class="badge"><Icon name="plug" size={12} />Adaptor terpasang</span>{/if}
          </div>
        </div>
        <div class="big {level(pct)}">{pct}<span>%</span></div>
      </div>
      {@render meter(b)}
      <div class="facts">
        {#if timeText(b)}<div><span class="faint">Estimasi</span>{timeText(b)}</div>{/if}
        {#if b.energyRate}<div><span class="faint">Daya</span>{b.energyRate.toFixed(1)} W</div>{/if}
        {#if b.capacity}<div><span class="faint">Kesehatan</span>{Math.round(b.capacity)}% dari kapasitas desain</div>{/if}
        {#if b.vendor}<div><span class="faint">Produsen</span>{b.vendor}</div>{/if}
      </div>
    </div>
  {/each}

  <div class="section-title">Perangkat periferal</div>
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
            {#if b.updatedAt}<span class="faint">Diperbarui {ago(b.updatedAt)}</span>{/if}
          </div>
        </div>
        <div class="side">
          <div class="pct {level(pct)}">{pct}%</div>
          {@render meter(b)}
        </div>
      </div>
    {:else}
      <div class="empty">Tidak ada perangkat periferal yang melaporkan baterai.</div>
    {/each}
  </div>

  <div class="notice" style="margin-top: 14px">
    <Icon name="info" />
    <span>
      Perangkat yang tidak muncul di sini belum melaporkan baterainya ke sistem. Untuk headset
      Bluetooth, laporan baterai lewat profil HFP biasanya baru tersedia setelah fitur
      <span class="mono">Experimental</span> BlueZ diaktifkan di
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
  .meter {
    height: 8px;
    border-radius: 999px;
    background: var(--surface-2);
    overflow: hidden;
  }
  .hero .meter {
    height: 10px;
  }
  .fill {
    height: 100%;
    border-radius: inherit;
    transition: width 0.4s ease;
  }
  .fill.ok {
    background: var(--ok);
  }
  .fill.warn {
    background: var(--warn);
  }
  .fill.danger {
    background: var(--danger);
  }
  .big.danger,
  .pct.danger {
    color: var(--danger);
  }
  .big.warn,
  .pct.warn {
    color: var(--warn);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 28px;
    font-size: 13px;
  }
  .facts div {
    display: flex;
    flex-direction: column;
  }
  .facts .faint {
    font-size: 11.5px;
  }
  .side {
    width: 120px;
    display: flex;
    flex-direction: column;
    gap: 6px;
    align-items: flex-end;
  }
  .side .meter {
    width: 100%;
  }
  .pct {
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
</style>
