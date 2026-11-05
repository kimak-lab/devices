<script lang="ts">
  import * as audio from '../../bindings/devices/internal/audio';
  import Icon, { type IconName } from '../lib/Icon.svelte';
  import { app, run } from '../lib/store.svelte';

  type Kind = 'sink' | 'source';
  const svc = audio.Service;

  const st = $derived(app.audio);
  // Card yang punya lebih dari satu profil yang bisa dipilih (selain "off").
  const cards = $derived(
    (st?.cards ?? []).filter((c) => c.profiles.filter((p) => p.available && p.name !== 'off').length > 1),
  );

  // Selama slider digeser, tampilkan nilai lokal agar tidak "melompat"
  // karena event dari backend yang datang terlambat.
  let dragging = $state<Record<string, number>>({});
  const lastSent: Record<string, number> = {};

  function volumeOf(n: audio.Node): number {
    return dragging[n.name] ?? n.volume;
  }

  function onInput(kind: Kind, n: audio.Node, value: number) {
    dragging[n.name] = value;
    const now = performance.now();
    if (now - (lastSent[n.name] ?? 0) > 80) {
      lastSent[n.name] = now;
      setVolume(kind, n, value);
    }
  }

  async function onChange(kind: Kind, n: audio.Node, value: number) {
    await setVolume(kind, n, value);
    delete dragging[n.name];
  }

  function setVolume(kind: Kind, n: audio.Node, value: number) {
    return run(() => (kind === 'sink' ? svc.SetSinkVolume(n.name, value) : svc.SetSourceVolume(n.name, value)));
  }

  function toggleMute(kind: Kind, n: audio.Node) {
    run(() => (kind === 'sink' ? svc.SetSinkMute(n.name, !n.mute) : svc.SetSourceMute(n.name, !n.mute)));
  }

  function makeDefault(kind: Kind, n: audio.Node) {
    run(
      () => (kind === 'sink' ? svc.SetDefaultSink(n.name) : svc.SetDefaultSource(n.name)),
      `${n.description} jadi ${kind === 'sink' ? 'output' : 'input'} utama`,
    );
  }

  function setPort(kind: Kind, n: audio.Node, port: string) {
    run(() => (kind === 'sink' ? svc.SetSinkPort(n.name, port) : svc.SetSourcePort(n.name, port)));
  }

  function setProfile(c: audio.Card, profile: string) {
    run(() => svc.SetCardProfile(c.name, profile), 'Profil diganti');
  }

  function nodeIcon(kind: Kind, n: audio.Node): IconName {
    if (n.bus === 'bluetooth') return 'headphones';
    if (kind === 'source') return 'mic';
    if (/headphone|headset/i.test(n.activePort) || n.icon.includes('headset')) return 'headphones';
    return 'speaker';
  }

  function busLabel(bus: string): string {
    return ({ bluetooth: 'Bluetooth', usb: 'USB', pci: 'Internal' } as Record<string, string>)[bus] ?? bus;
  }

  // Penjelasan singkat untuk profil Bluetooth yang sering membingungkan.
  function profileHint(c: audio.Card): string {
    if (c.bus !== 'bluetooth') return '';
    if (c.activeProfile.startsWith('a2dp')) return 'A2DP: kualitas suara tinggi, mikrofon headset tidak aktif.';
    if (c.activeProfile.startsWith('headset') || c.activeProfile.includes('hfp') || c.activeProfile.includes('hsp'))
      return 'HFP/HSP: mikrofon aktif, kualitas suara lebih rendah (untuk panggilan).';
    return '';
  }
</script>

{#snippet nodeRow(kind: Kind, n: audio.Node)}
  {@const vol = volumeOf(n)}
  <div class="row node" class:default={n.isDefault}>
    <button
      class="radio"
      role="radio"
      aria-checked={n.isDefault}
      title={n.isDefault ? 'Perangkat utama' : 'Jadikan perangkat utama'}
      onclick={() => !n.isDefault && makeDefault(kind, n)}
    ></button>
    <div class="row-icon" class:on={n.isDefault}><Icon name={nodeIcon(kind, n)} /></div>
    <div class="row-main">
      <div class="row-title">{n.description}</div>
      <div class="row-sub">
        {#if n.isDefault}<span class="badge accent">Utama</span>{/if}
        {#if n.bus}<span>{busLabel(n.bus)}</span>{/if}
        {#if n.state === 'running'}<span class="badge ok">Aktif</span>{/if}
        {#if n.ports.length > 1}
          <select
            value={n.activePort}
            onchange={(e) => setPort(kind, n, e.currentTarget.value)}
            aria-label="Port"
          >
            {#each n.ports as p (p.name)}
              <option value={p.name} disabled={!p.available}>
                {p.description}{p.available ? '' : ' (tidak terpasang)'}
              </option>
            {/each}
          </select>
        {/if}
      </div>
      <div class="volume">
        <button
          class="btn ghost icon-only"
          class:muted-btn={n.mute}
          title={n.mute ? 'Nyalakan suara' : 'Bisukan'}
          onclick={() => toggleMute(kind, n)}
        >
          <Icon name={n.mute ? (kind === 'sink' ? 'volume-x' : 'mic-off') : kind === 'sink' ? 'volume' : 'mic'} size={17} />
        </button>
        <input
          type="range"
          min="0"
          max="150"
          step="1"
          value={vol}
          class:dim={n.mute}
          aria-label="Volume {n.description}"
          oninput={(e) => onInput(kind, n, +e.currentTarget.value)}
          onchange={(e) => onChange(kind, n, +e.currentTarget.value)}
        />
        <span class="vol" class:over={vol > 100}>{vol}%</span>
      </div>
    </div>
  </div>
{/snippet}

{#if !st}
  <div class="empty">Memuat…</div>
{:else if !st.available}
  <div class="notice danger"><Icon name="alert" />{st.error}</div>
{:else}
  {#if st.error}<div class="notice danger" style="margin-bottom: 14px"><Icon name="alert" />{st.error}</div>{/if}

  <div class="section-title">Output</div>
  <div class="card list" role="radiogroup" aria-label="Output">
    {#each st.sinks as n (n.name)}
      {@render nodeRow('sink', n)}
    {:else}
      <div class="empty">Tidak ada output audio.</div>
    {/each}
  </div>

  <div class="section-title">Input</div>
  <div class="card list" role="radiogroup" aria-label="Input">
    {#each st.sources as n (n.name)}
      {@render nodeRow('source', n)}
    {:else}
      <div class="empty">Tidak ada input audio (mikrofon).</div>
    {/each}
  </div>

  {#if cards.length}
    <div class="section-title">Profil perangkat</div>
    <div class="card list">
      {#each cards as c (c.name)}
        <div class="row">
          <div class="row-icon"><Icon name={c.bus === 'bluetooth' ? 'bluetooth' : 'chip'} /></div>
          <div class="row-main">
            <div class="row-title">{c.description}</div>
            <div class="row-sub">
              <span>{busLabel(c.bus)}</span>
              {#if profileHint(c)}<span class="faint">{profileHint(c)}</span>{/if}
            </div>
          </div>
          <select value={c.activeProfile} onchange={(e) => setProfile(c, e.currentTarget.value)} aria-label="Profil">
            {#each c.profiles as p (p.name)}
              {#if p.available || p.name === c.activeProfile}
                <option value={p.name}>{p.name === 'off' ? 'Mati' : p.description}</option>
              {/if}
            {/each}
          </select>
        </div>
      {/each}
    </div>
  {/if}

  <p class="faint server">{st.server}</p>
{/if}

<style>
  .node {
    align-items: flex-start;
    padding-top: 14px;
    padding-bottom: 10px;
  }
  .node .row-sub select {
    height: 26px;
    font-size: 12.5px;
  }
  .radio {
    flex: none;
    width: 18px;
    height: 18px;
    margin-top: 9px;
    border-radius: 50%;
    border: 2px solid var(--border);
    background: var(--surface);
    padding: 0;
  }
  .radio[aria-checked='true'] {
    border-color: var(--accent);
    background: radial-gradient(var(--accent) 0 4px, var(--surface) 5px);
  }
  .volume {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
    max-width: 520px;
  }
  .volume .btn {
    margin-left: -8px;
  }
  .muted-btn {
    color: var(--danger);
  }
  input.dim {
    opacity: 0.45;
  }
  .vol {
    width: 44px;
    text-align: right;
    font-variant-numeric: tabular-nums;
    font-size: 13px;
    color: var(--text-2);
  }
  .vol.over {
    color: var(--warn);
  }
  .server {
    margin: 16px 4px 0;
    font-size: 12px;
  }
</style>
