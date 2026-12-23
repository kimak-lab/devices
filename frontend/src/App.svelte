<script lang="ts">
  import { onMount } from 'svelte';
  import { Browser } from '@wailsio/runtime';
  import Icon, { type IconName } from './lib/Icon.svelte';
  import PairingDialog from './lib/PairingDialog.svelte';
  import UpdateNotice from './lib/UpdateNotice.svelte';
  import { releaseURL } from './lib/links';
  import { app, run, start, toasts } from './lib/store.svelte';
  import Home from './views/Home.svelte';
  import Performance from './views/Performance.svelte';
  import Bluetooth from './views/Bluetooth.svelte';
  import Network from './views/Network.svelte';
  import Battery from './views/Battery.svelte';
  import Usb from './views/Usb.svelte';
  import Audio from './views/Audio.svelte';
  import Settings from './views/Settings.svelte';
  import { t } from './lib/i18n.svelte';

  const tabs = ['home', 'performance', 'bluetooth', 'network', 'battery', 'usb', 'audio', 'settings'] as const;
  type Tab = (typeof tabs)[number];

  let tab = $state<Tab>(loadTab());

  function loadTab(): Tab {
    try {
      const t = location.hash.slice(1) || localStorage.getItem('tab');
      return tabs.find((id) => id === t) ?? 'home';
    } catch {
      return 'home';
    }
  }

  function select(t: Tab) {
    tab = t;
    try {
      localStorage.setItem('tab', t);
    } catch {}
  }

  const nav = $derived<{ id: Tab; label: string; icon: IconName; count: string }[]>([
    { id: 'home', label: t('Home'), icon: 'home', count: '' },
    { id: 'performance', label: t('Performance'), icon: 'chip', count: '' },
    {
      id: 'bluetooth',
      label: 'Bluetooth',
      icon: 'bluetooth',
      count: app.bluetooth ? `${(app.bluetooth.devices ?? []).filter((d) => d.connected).length}` : '',
    },
    {
      id: 'network',
      label: t('Network'),
      icon: 'wifi',
      count: app.network ? `${(app.network.devices ?? []).filter((d) => d.state === 'connected').length}` : '',
    },
    {
      id: 'battery',
      label: t('Battery'),
      icon: 'battery',
      count: app.power ? `${(app.power.batteries ?? []).length}` : '',
    },
    {
      id: 'usb',
      label: 'USB',
      icon: 'usb',
      count: app.usb ? `${(app.usb.devices ?? []).filter((d) => !d.isHub).length}` : '',
    },
    {
      id: 'audio',
      label: 'Audio',
      icon: 'volume',
      count: app.audio ? `${(app.audio.sinks ?? []).length + (app.audio.sources ?? []).length}` : '',
    },
    { id: 'settings', label: t('Settings'), icon: 'settings', count: '' },
  ]);

  const titles = $derived<Record<Tab, { title: string; sub: string }>>({
    home: { title: t('Home'), sub: t('Your devices at a glance') },
    performance: { title: t('Performance'), sub: t('CPU, memory, and graphics usage') },
    bluetooth: { title: 'Bluetooth', sub: t('Connect, pair, and manage wireless devices') },
    network: { title: t('Network'), sub: t('Wi-Fi and Ethernet connections') },
    battery: { title: t('Battery'), sub: t('Battery levels of the laptop and peripherals') },
    usb: { title: 'USB', sub: t('Devices plugged into USB ports, updated automatically') },
    audio: { title: 'Audio', sub: t('Outputs, inputs, apps, and sound device profiles') },
    settings: { title: t('Settings'), sub: t('Startup, notifications, language, theme, and updates') },
  });

  onMount(start);
</script>

<div class="shapes" aria-hidden="true">
  <span></span><span></span><span></span>
</div>

<div class="shell">
  <aside class="sidebar glass">
    <div class="brand">
      <img src="/devices.png" alt="" width="34" height="34" />
      <div>
        <div class="brand-name">Device Manager</div>
        <div class="brand-sub">{t('Peripherals')}</div>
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

    <div class="sidebar-foot">
      {#if app.update?.version}
        <UpdateNotice update={app.update} />
      {/if}
      {#if app.version === 'dev'}
        <span class="version">{t('Development build')}</span>
      {:else if app.version}
        <button class="link version" title={t('View release notes')} onclick={() => run(() => Browser.OpenURL(releaseURL(app.version)))}>
          v{app.version}
        </button>
      {/if}
    </div>
  </aside>

  <main>
    <header>
      <h1>{titles[tab].title}</h1>
      <p class="muted">{titles[tab].sub}</p>
    </header>
    <div class="content">
      {#if tab === 'home'}
        <Home onOpen={select} />
      {:else if tab === 'performance'}
        <Performance />
      {:else if tab === 'bluetooth'}
        <Bluetooth />
      {:else if tab === 'network'}
        <Network />
      {:else if tab === 'battery'}
        <Battery />
      {:else if tab === 'usb'}
        <Usb />
      {:else if tab === 'audio'}
        <Audio />
      {:else}
        <Settings />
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
  /* Solid circles that give the glass panels something to blur. */
  .shapes {
    position: fixed;
    inset: 0;
    z-index: -1;
    overflow: hidden;
    pointer-events: none;
  }
  .shapes span {
    position: absolute;
    border-radius: 50%;
  }
  .shapes span:nth-child(1) {
    width: 460px;
    height: 460px;
    top: -150px;
    right: -90px;
    background: var(--shape-1);
  }
  .shapes span:nth-child(2) {
    width: 380px;
    height: 380px;
    bottom: -110px;
    left: 90px;
    background: var(--shape-2);
  }
  .shapes span:nth-child(3) {
    width: 240px;
    height: 240px;
    bottom: 12%;
    right: 14%;
    background: var(--shape-3);
  }

  .shell {
    display: grid;
    grid-template-columns: 232px 1fr;
    height: 100%;
  }

  .sidebar {
    margin: 12px 0 12px 12px;
    padding: 18px 12px;
    overflow-y: auto;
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
    background: var(--control-hover);
    color: var(--text);
    box-shadow: inset 0 1px 0 var(--glass-edge), 0 2px 8px rgb(0 0 0 / 0.08);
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

  .sidebar-foot {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .version {
    align-self: flex-start;
    padding: 0 10px;
    font-size: 12px;
    font-weight: 400;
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
    border: 1px solid var(--glass-border);
    background: var(--popover);
    box-shadow: inset 0 1px 0 var(--glass-edge), var(--shadow-pop);
    font-size: 13px;
    animation: rise 0.18s ease-out;
  }
  .toast.error {
    background: #b3261e;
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
