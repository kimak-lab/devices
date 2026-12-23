<script lang="ts">
  import * as audio from '../../bindings/devices/internal/audio';
  import { profileHint, profileLabel } from '../lib/audio';
  import Icon, { type IconName } from '../lib/Icon.svelte';
  import Select from '../lib/Select.svelte';
  import NodeVolume from '../lib/NodeVolume.svelte';
  import VolumeControl from '../lib/VolumeControl.svelte';
  import { app, run } from '../lib/store.svelte';
  import { t, tr } from '../lib/i18n.svelte';

  type Kind = 'sink' | 'source';
  const svc = audio.Service;

  const st = $derived(app.audio);
  // Only cards that offer a choice of profiles, not counting "off".
  const cards = $derived(
    (st?.cards ?? []).filter((c) => (c.profiles ?? []).filter((p) => p.available && p.name !== 'off').length > 1),
  );

  const streams = $derived(app.streams?.streams ?? []);
  const outputs = $derived((st?.sinks ?? []).map((n) => ({ value: n.name, label: n.description })));

  function outputOf(s: audio.Stream): string {
    return (st?.sinks ?? []).find((n) => n.index === s.sink)?.name ?? '';
  }

  function makeDefault(kind: Kind, n: audio.Node) {
    run(
      () => (kind === 'sink' ? svc.SetDefaultSink(n.name) : svc.SetDefaultSource(n.name)),
      t(kind === 'sink' ? '{name} is now the default output' : '{name} is now the default input', { name: n.description }),
    );
  }

  function setPort(kind: Kind, n: audio.Node, port: string) {
    run(() => (kind === 'sink' ? svc.SetSinkPort(n.name, port) : svc.SetSourcePort(n.name, port)));
  }

  function setProfile(c: audio.Card, profile: string) {
    run(() => svc.SetCardProfile(c.name, profile), t('Profile changed'));
  }

  function nodeIcon(kind: Kind, n: audio.Node): IconName {
    if (n.bus === 'bluetooth') return 'headphones';
    if (kind === 'source') return 'mic';
    if (/headphone|headset/i.test(n.activePort) || n.icon.includes('headset')) return 'headphones';
    return 'speaker';
  }

  function portOptions(n: audio.Node) {
    return (n.ports ?? []).map((p) => ({
      value: p.name,
      label: p.description,
      hint: p.available ? undefined : t('Not plugged in'),
      disabled: !p.available,
    }));
  }

  // Unavailable profiles are hidden, except the active one.
  function profileOptions(c: audio.Card) {
    return (c.profiles ?? [])
      .filter((p) => p.available || p.name === c.activeProfile)
      .map((p) => ({ value: p.name, label: profileLabel(p) }));
  }

  function busLabel(bus: string): string {
    return ({ bluetooth: 'Bluetooth', usb: 'USB', pci: t('Internal') } as Record<string, string>)[bus] ?? bus;
  }

</script>

{#snippet nodeRow(kind: Kind, n: audio.Node)}
  <div class="row node" class:default={n.isDefault}>
    <button
      class="radio"
      role="radio"
      aria-checked={n.isDefault}
      title={n.isDefault ? t('Default device') : t('Set as default device')}
      onclick={() => !n.isDefault && makeDefault(kind, n)}
    ></button>
    <div class="row-icon" class:on={n.isDefault}><Icon name={nodeIcon(kind, n)} /></div>
    <div class="row-main">
      <div class="row-title">{n.description}</div>
      <div class="row-sub">
        {#if n.isDefault}<span class="badge accent">{t('Default')}</span>{/if}
        {#if n.bus}<span>{busLabel(n.bus)}</span>{/if}
        {#if n.state === 'running'}<span class="badge ok">{t('Active')}</span>{/if}
        {#if (n.ports ?? []).length > 1}
          <Select
            small
            label={t('Port')}
            value={n.activePort}
            options={portOptions(n)}
            onchange={(port) => setPort(kind, n, port)}
          />
        {/if}
      </div>
      <NodeVolume {kind} node={n} />
    </div>
  </div>
{/snippet}

{#if !st}
  <div class="empty">{t('Loading…')}</div>
{:else if !st.available}
  <div class="notice glass danger"><Icon name="alert" />{tr(st.error)}</div>
{:else}
  {#if st.error}<div class="notice glass danger" style="margin-bottom: 14px"><Icon name="alert" />{tr(st.error)}</div>{/if}

  <div class="section-title">{t('Output')}</div>
  <div class="card list" role="radiogroup" aria-label={t('Output')}>
    {#each st.sinks as n (n.name)}
      {@render nodeRow('sink', n)}
    {:else}
      <div class="empty">{t('No audio outputs.')}</div>
    {/each}
  </div>

  <div class="section-title">{t('Input')}</div>
  <div class="card list" role="radiogroup" aria-label={t('Input')}>
    {#each st.sources as n (n.name)}
      {@render nodeRow('source', n)}
    {:else}
      <div class="empty">{t('No audio inputs (microphones).')}</div>
    {/each}
  </div>

  <div class="section-title">{t('Apps')}</div>
  <div class="card list">
    {#if app.streams?.error}<div class="empty">{tr(app.streams.error)}</div>{/if}
    {#each streams as s (s.index)}
      <div class="row node">
        <div class="row-icon" class:on={!s.paused}><Icon name="volume" /></div>
        <div class="row-main">
          <div class="row-title">{tr(s.app)}</div>
          <div class="row-sub">
            {#if s.paused}<span class="badge">{t('Paused')}</span>{/if}
            {#if s.title}<span>{s.title}</span>{/if}
            {#if outputs.length > 1}
              <Select
                small
                label={t('Output of {name}', { name: tr(s.app) })}
                value={outputOf(s)}
                options={outputs}
                onchange={(sink) => run(() => svc.MoveStream(s.index, sink))}
              />
            {/if}
          </div>
          <VolumeControl
            volume={s.volume}
            mute={s.mute}
            label={tr(s.app)}
            onvolume={(v) => svc.SetStreamVolume(s.index, v)}
            onmute={(m) => svc.SetStreamMute(s.index, m)}
          />
        </div>
      </div>
    {:else}
      {#if !app.streams?.error}<div class="empty">{t('No app is playing sound.')}</div>{/if}
    {/each}
  </div>

  {#if cards.length}
    <div class="section-title">{t('Device profiles')}</div>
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
          <Select
            label={t('Profile')}
            value={c.activeProfile}
            options={profileOptions(c)}
            onchange={(profile) => setProfile(c, profile)}
          />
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
  .radio {
    flex: none;
    width: 20px;
    height: 20px;
    margin-top: 8px;
    border-radius: 50%;
    border: 2px solid var(--track);
    background: var(--control);
    padding: 0;
    display: grid;
    place-items: center;
    transition: border-color 0.15s, box-shadow 0.15s;
  }
  .radio::after {
    content: '';
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--accent);
    transform: scale(0);
    transition: transform 0.18s cubic-bezier(0.3, 1.4, 0.5, 1);
  }
  .radio:hover {
    border-color: var(--accent);
    box-shadow: 0 0 0 4px var(--accent-soft);
  }
  .radio[aria-checked='true'] {
    border-color: var(--accent);
  }
  .radio[aria-checked='true']::after {
    transform: scale(1);
  }
  .server {
    margin: 16px 4px 0;
    font-size: 12px;
  }
</style>
