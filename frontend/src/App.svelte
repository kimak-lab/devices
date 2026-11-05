<script lang="ts">
  import { onMount } from 'svelte';
  import Icon, { type IconName } from './lib/Icon.svelte';
  import PairingDialog from './lib/PairingDialog.svelte';
  import { app, start, toasts } from './lib/store.svelte';
  import Bluetooth from './views/Bluetooth.svelte';
  import Battery from './views/Battery.svelte';
  import Usb from './views/Usb.svelte';
  import Audio from './views/Audio.svelte';

  type Tab = 'bluetooth' | 'battery' | 'usb' | 'audio';

  let tab = $state<Tab>(loadTab());

  function loadTab(): Tab {
    try {
      const t = location.hash.slice(1) || localStorage.getItem('tab');
      if (t === 'bluetooth' || t === 'battery' || t === 'usb' || t === 'audio') return t;
    } catch {}
    return 'bluetooth';
  }

  function select(t: Tab) {
    tab = t;
    try {
      localStorage.setItem('tab', t);
    } catch {}
  }

  const nav = $derived<{ id: Tab; label: string; icon: IconName; count: string }[]>([
    {
      id: 'bluetooth',
      label: 'Bluetooth',
      icon: 'bluetooth',
      count: app.bluetooth ? `${app.bluetooth.devices.filter((d) => d.connected).length}` : '',
    },
    {
      id: 'battery',
      label: 'Baterai',
      icon: 'battery',
      count: app.power ? `${app.power.batteries.length}` : '',
    },
    {
      id: 'usb',
      label: 'USB',
      icon: 'usb',
      count: app.usb ? `${app.usb.devices.filter((d) => !d.isHub).length}` : '',
    },
    {
      id: 'audio',
      label: 'Audio',
      icon: 'volume',
      count: app.audio ? `${app.audio.sinks.length + app.audio.sources.length}` : '',
    },
  ]);

  const titles: Record<Tab, { title: string; sub: string }> = {
    bluetooth: { title: 'Bluetooth', sub: 'Hubungkan, pair, dan kelola perangkat nirkabel' },
    battery: { title: 'Baterai', sub: 'Level baterai laptop dan perangkat periferal' },
    usb: { title: 'USB', sub: 'Perangkat yang tercolok ke port USB, diperbarui otomatis' },
    audio: { title: 'Audio', sub: 'Output, input, volume, dan profil perangkat suara' },
  };

  onMount(start);
</script>

<div class="shell">
  <aside class="sidebar">
    <div class="brand">
      <div class="brand-mark"><Icon name="chip" size={18} /></div>
      <div>
        <div class="brand-name">Device Manager</div>
        <div class="brand-sub">Perangkat periferal</div>
      </div>
    </div>

    <nav>
      {#each nav as item (item.id)}
        <button class="nav-item" class:active={tab === item.id} onclick={() => select(item.id)}>
          <Icon name={item.icon} />
          <span>{item.label}</span>
          {#if item.count !== ''}<span class="nav-count">{item.count}</span>{/if}
        </button>
      {/each}
    </nav>
  </aside>

  <main>
    <header>
      <h1>{titles[tab].title}</h1>
      <p class="muted">{titles[tab].sub}</p>
    </header>
    <div class="content">
      {#if tab === 'bluetooth'}
        <Bluetooth />
      {:else if tab === 'battery'}
        <Battery />
      {:else if tab === 'usb'}
        <Usb />
      {:else}
        <Audio />
      {/if}
    </div>
  </main>
</div>

{#if app.pairing}
  {#key app.pairing.id}
    <PairingDialog prompt={app.pairing} />
  {/key}
{/if}

<div class="toasts" aria-live="polite">
  {#each toasts as t (t.id)}
    <div class="toast" class:error={t.kind === 'error'}>
      <Icon name={t.kind === 'error' ? 'alert' : 'check'} size={16} />
      <span>{t.text}</span>
    </div>
  {/each}
</div>

<style>
  .shell {
    display: grid;
    grid-template-columns: 220px 1fr;
    height: 100%;
  }

  .sidebar {
    background: var(--sidebar);
    border-right: 1px solid var(--border);
    padding: 18px 12px;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .brand {
    display: flex;
    gap: 10px;
    align-items: center;
    padding: 0 6px;
  }
  .brand-mark {
    width: 34px;
    height: 34px;
    border-radius: 10px;
    background: var(--accent);
    color: var(--accent-text);
    display: grid;
    place-items: center;
  }
  .brand-name {
    font-weight: 700;
  }
  .brand-sub {
    font-size: 12px;
    color: var(--text-3);
  }

  nav {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .nav-item {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 38px;
    padding: 0 10px;
    border: none;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text-2);
    font-weight: 500;
    text-align: left;
  }
  .nav-item:hover {
    background: var(--surface-2);
    color: var(--text);
  }
  .nav-item.active {
    background: var(--surface);
    color: var(--text);
    box-shadow: var(--shadow);
  }
  .nav-item.active :global(.icon) {
    color: var(--accent);
  }
  .nav-item span:first-of-type {
    flex: 1;
  }
  .nav-count {
    font-size: 12px;
    font-variant-numeric: tabular-nums;
    color: var(--text-3);
  }

  main {
    overflow-y: auto;
    min-width: 0;
  }
  header {
    padding: 26px 32px 6px;
    max-width: 920px;
  }
  h1 {
    margin: 0;
    font-size: 22px;
    font-weight: 700;
  }
  header p {
    margin: 2px 0 0;
  }
  .content {
    padding: 18px 32px 40px;
    max-width: 920px;
  }

  .toasts {
    position: fixed;
    bottom: 18px;
    right: 18px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    z-index: 50;
    max-width: 420px;
  }
  .toast {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    padding: 10px 14px;
    border-radius: var(--radius-sm);
    background: var(--text);
    color: var(--bg);
    box-shadow: 0 6px 20px rgb(0 0 0 / 0.2);
    font-size: 13px;
    animation: rise 0.18s ease-out;
  }
  .toast.error {
    background: var(--danger);
    color: #fff;
  }
  .toast :global(.icon) {
    flex: none;
    margin-top: 1px;
  }
  @keyframes rise {
    from {
      transform: translateY(8px);
      opacity: 0;
    }
  }
</style>
