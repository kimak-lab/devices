<script lang="ts">
  import { Clipboard } from '@wailsio/runtime';
  import * as bluetooth from '../../bindings/devices/internal/bluetooth';
  import * as power from '../../bindings/devices/internal/power';
  import * as audio from '../../bindings/devices/internal/audio';
  import BatteryHistory from '../lib/BatteryHistory.svelte';
  import Meter from '../lib/Meter.svelte';
  import NodeVolume from '../lib/NodeVolume.svelte';
  import Icon, { bluezIcon } from '../lib/Icon.svelte';
  import { profileHint, profileKind, profileLabel } from '../lib/audio';
  import { audioCard, batteryInfo, batteryLevel } from '../lib/bt';
  import { app, run, toast } from '../lib/store.svelte';
  import { t } from '../lib/i18n.svelte';

  let {
    device: d,
    adapter,
    onBack,
  }: { device: bluetooth.Device; adapter: bluetooth.Adapter | null; onBack: () => void } = $props();

  const bt = bluetooth.Service;
  const HISTORY_HOURS = 24 * 7;

  let busy = $state('');
  let editing = $state(false);
  let aliasDraft = $state('');
  let confirmRemove = $state(false);
  let history = $state<power.HistoryPoint[]>([]);

  const info = $derived(d.details);
  const battery = $derived(batteryInfo(d));
  const upowerPath = $derived(battery?.upower?.path ?? '');
  const upowerUpdated = $derived(battery?.upower?.updatedAt ?? 0);

  // Reading `upowerUpdated` reloads the history on every battery update.
  $effect(() => {
    const path = upowerPath;
    void upowerUpdated;
    if (!path) {
      history = [];
      return;
    }
    power.Service.GetHistory(path, HISTORY_HOURS)
      .then((h) => (history = h ?? []))
      .catch(() => (history = []));
  });

  const card = $derived(audioCard(d));
  // The backend sorts profiles by priority; "off" is moved to the end.
  const profiles = $derived.by(() => {
    if (!card) return [];
    const list = (card.profiles ?? []).filter((p) => p.available || p.name === card.activeProfile);
    return [...list.filter((p) => p.name !== 'off'), ...list.filter((p) => p.name === 'off')];
  });

  const sinks = $derived(card ? (app.audio?.sinks ?? []).filter((n) => n.card === card.name) : []);
  const sources = $derived(card ? (app.audio?.sources ?? []).filter((n) => n.card === card.name) : []);

  function makeDefault(kind: 'sink' | 'source', n: audio.Node) {
    act(
      '',
      () => (kind === 'sink' ? audio.Service.SetDefaultSink(n.name) : audio.Service.SetDefaultSource(n.name)),
      t(kind === 'sink' ? '{name} is now the default output' : '{name} is now the default input', { name: d.name }),
    );
  }

  const profileIcon = { a2dp: 'headphones', hfp: 'mic', off: 'power', '': 'speaker' } as const;

  function setProfile(c: audio.Card, p: audio.Profile) {
    if (p.name === c.activeProfile) return;
    act(t('Changing profile…'), () => audio.Service.SetCardProfile(c.name, p.name), t('Profile: {name}', { name: profileLabel(p) }));
  }

  const kind = $derived([info.majorClass, info.minorClass].filter(Boolean).join(' · ') || t('Unknown'));

  // True when the vendor ID does not match the device name, e.g. a Keychron
  // keyboard that identifies itself as Apple in Mac mode.
  const idMismatch = $derived.by(() => {
    const v = info.deviceId?.vendorName;
    if (!v) return false;
    const brand = v.split(/[\s,]/)[0].toLowerCase();
    return !d.name.toLowerCase().includes(brand) && !info.name.toLowerCase().includes(brand);
  });

  const reconnectLabel = $derived<Record<string, string>>({
    none: t('Does not reconnect automatically'),
    host: t('Laptop reconnects'),
    device: t('Device reconnects'),
    any: t('Laptop or device'),
  });

  async function act(label: string, fn: () => Promise<void>, ok?: string) {
    busy = label;
    try {
      await run(fn, ok);
    } finally {
      busy = '';
    }
  }

  function startEdit() {
    aliasDraft = d.name;
    editing = true;
  }

  async function saveAlias() {
    const v = aliasDraft.trim();
    editing = false;
    if (v === d.name) return;
    await act('', () => bt.SetAlias(d.path, v), v ? t('Name changed') : t('Original name restored'));
  }

  async function remove() {
    confirmRemove = false;
    await act(t('Removing…'), () => bt.Remove(d.path), t('{name} removed', { name: d.name }));
    onBack();
  }

  async function copy(text: string) {
    try {
      await Clipboard.SetText(text);
      toast(t('Copied to clipboard'));
    } catch {
      toast(t('Copy failed'), 'error');
    }
  }

  function hex(n: number, width: number) {
    return '0x' + n.toString(16).toUpperCase().padStart(width, '0');
  }
</script>

<button class="back btn ghost" onclick={onBack}>
  <span class="back-chev"><Icon name="chevron" size={16} /></span>{t('All devices')}
</button>

<div class="card head">
  <div class="big-icon" class:on={d.connected}><Icon name={bluezIcon(d.icon)} size={30} /></div>
  <div class="head-main">
    {#if editing}
      <form
        class="alias-form"
        onsubmit={(e) => {
          e.preventDefault();
          saveAlias();
        }}
      >
        <!-- svelte-ignore a11y_autofocus -->
        <input type="text" bind:value={aliasDraft} autofocus maxlength="248" aria-label={t('Device name')}
          onkeydown={(e) => e.key === 'Escape' && (editing = false)} />
        <button class="btn primary" type="submit"><Icon name="check" size={16} />{t('Save')}</button>
        <button class="btn" type="button" onclick={() => (editing = false)}>{t('Cancel')}</button>
      </form>
      {#if info.name && aliasDraft.trim() !== info.name}
        <button class="link" type="button" onclick={() => (aliasDraft = '')}>
          {t('Clear to restore the original name "{name}"', { name: info.name })}
        </button>
      {/if}
    {:else}
      <div class="title-row">
        <h2>{d.name}</h2>
        <button class="btn ghost icon-only" title={t('Rename')} onclick={startEdit} disabled={!!busy}>
          <Icon name="pencil" size={16} />
        </button>
      </div>
      {#if info.name && info.name !== d.name}
        <div class="faint">{t('Original name: {name}', { name: info.name })}</div>
      {/if}
    {/if}
    <div class="row-sub badges">
      {#if busy}
        <span class="badge accent"><Icon name="loader" size={12} class="spin" />{busy}</span>
      {:else if d.connected}
        <span class="badge ok">{t('Connected')}</span>
      {:else if d.paired}
        <span class="badge">{t('Not connected')}</span>
      {:else}
        <span class="badge">{t('Not paired')}</span>
      {/if}
      {#if d.blocked}<span class="badge danger">{t('Blocked')}</span>{/if}
      <span>{kind}</span>
    </div>
  </div>
  <div class="head-actions">
    {#if d.connected}
      <button class="btn" disabled={!!busy} onclick={() => act(t('Disconnecting…'), () => bt.Disconnect(d.path))}>
        <Icon name="unlink" size={16} />{t('Disconnect')}
      </button>
    {:else if d.paired}
      <button class="btn primary" disabled={!!busy || !adapter?.powered || d.blocked}
        onclick={() => act(t('Connecting…'), () => bt.Connect(d.path), t('{name} connected', { name: d.name }))}>
        <Icon name="link" size={16} />{t('Connect')}
      </button>
    {:else}
      <button class="btn primary" disabled={!!busy || !adapter?.powered}
        onclick={() => act(t('Pairing…'), () => bt.Pair(d.path), t('{name} paired', { name: d.name }))}>{t('Pair')}</button>
    {/if}
  </div>
</div>

<div class="grid">
  {#if battery}
    {@const lvl = batteryLevel(battery.percentage)}
    <section class="card pad span-2">
      <div class="sec-head">
        <h3>{t('Battery')}</h3>
        <span class="faint small">
          {battery.source === 'bluez' ? t('Reported via BlueZ (Battery1)') : t('Reported via HID to UPower')}
        </span>
      </div>
      <div class="bat-top">
        <div class="bat-big {lvl}">{battery.percentage}<span>%</span></div>
        <div class="bat-meter">
          <Meter value={battery.percentage} height={10} />
          {#if battery.upower?.state === 'fully-charged'}
            <span class="faint small">{t('Fully charged')}</span>
          {:else if battery.upower?.state === 'charging'}
            <span class="faint small">{t('Charging')}</span>
          {/if}
        </div>
      </div>
      {#if battery.upower}
        <div class="sub-title">{t('7-day history')}</div>
        <BatteryHistory points={history} hours={HISTORY_HOURS} />
      {/if}
    </section>
  {/if}

  {#if sinks.length || sources.length}
    <section class="card span-2">
      <h3 class="pad-h">{t('Volume')}</h3>
      <div class="list">
        {#each [...sinks.map((n) => ['sink', n] as const), ...sources.map((n) => ['source', n] as const)] as [k, n] (n.name)}
          <div class="row vol-row">
            <div class="row-icon" class:on={n.isDefault}><Icon name={k === 'sink' ? 'headphones' : 'mic'} size={18} /></div>
            <div class="row-main">
              <div class="row-sub">
                <span class="row-title">{k === 'sink' ? t('Output') : t('Microphone')}</span>
                {#if n.isDefault}
                  <span class="badge accent">{t('Default')}</span>
                {:else}
                  <button class="link" disabled={!!busy} onclick={() => makeDefault(k, n)}>
                    {k === 'sink' ? t('Set as default output') : t('Set as default input')}
                  </button>
                {/if}
              </div>
              <NodeVolume kind={k} node={n} />
            </div>
          </div>
        {/each}
      </div>
      {#if sinks.some((n) => !n.isDefault)}
        <p class="faint small vol-note">
          {t('Keyboard volume keys and the desktop panel only control the default output.')}
        </p>
      {/if}
    </section>
  {/if}

  {#if card && profiles.length}
    <section class="card span-2">
      <div class="sec-head pad-h">
        <h3>{t('Audio profile')}</h3>
        {#if profileHint(card)}<span class="faint small">{profileHint(card)}</span>{/if}
      </div>
      <div class="list" role="radiogroup" aria-label={t('Audio profile')}>
        {#each profiles as p (p.name)}
          {@const active = p.name === card.activeProfile}
          <button class="row profile" role="radio" aria-checked={active} disabled={!!busy}
            onclick={() => setProfile(card, p)}>
            <div class="row-icon" class:on={active}><Icon name={profileIcon[profileKind(p.name)]} size={18} /></div>
            <div class="row-main">
              <div class="row-title">{profileLabel(p)}</div>
              {#if p.name !== 'off'}
                <div class="row-sub">
                  {#if p.sources > 0}
                    <span class="badge"><Icon name="mic" size={12} />{t('Microphone')}</span>
                  {:else}
                    <span class="badge"><Icon name="mic-off" size={12} />{t('No microphone')}</span>
                  {/if}
                  {#if profileKind(p.name) === 'a2dp'}<span class="faint">{t('High quality')}</span>{/if}
                  {#if profileKind(p.name) === 'hfp'}<span class="faint">{t('For calls')}</span>{/if}
                </div>
              {/if}
            </div>
            {#if active}<span class="badge ok"><Icon name="check" size={12} />{t('Active')}</span>{/if}
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <section class="card">
    <h3 class="pad-h">{t('Settings')}</h3>
    <div class="list">
      <div class="row setting">
        <div class="row-main">
          <div class="row-title">{t('Trusted')}</div>
          <div class="row-sub">{t('Allowed to connect automatically without confirmation')}</div>
        </div>
        <button class="switch" role="switch" aria-checked={d.trusted} aria-label={t('Trusted')} disabled={!!busy || !d.paired}
          onclick={() => act('', () => bt.SetTrusted(d.path, !d.trusted))}></button>
      </div>
      {#if info.wakeAllowed !== null}
        <div class="row setting">
          <div class="row-main">
            <div class="row-title">{t('Wake the laptop')}</div>
            <div class="row-sub">{t('Press a key on the device to resume from suspend')}</div>
          </div>
          <button class="switch" role="switch" aria-checked={info.wakeAllowed} aria-label={t('Wake the laptop')} disabled={!!busy}
            onclick={() => act('', () => bt.SetWakeAllowed(d.path, !info.wakeAllowed))}></button>
        </div>
      {/if}
      <div class="row setting">
        <div class="row-main">
          <div class="row-title">{t('Block')}</div>
          <div class="row-sub">{t('Disconnect and reject all connections from this device')}</div>
        </div>
        <button class="switch danger-switch" role="switch" aria-checked={d.blocked} aria-label={t('Block')} disabled={!!busy}
          onclick={() => act('', () => bt.SetBlocked(d.path, !d.blocked), t(d.blocked ? '{name} unblocked' : '{name} blocked', { name: d.name }))}></button>
      </div>
    </div>
  </section>

  <section class="card">
    <h3 class="pad-h">{t('Information')}</h3>
    <dl class="facts">
      <div>
        <dt>{t('Address')}</dt>
        <dd>
          <button class="copy mono" title={t('Copy address')} onclick={() => copy(d.address)}>{d.address}</button>
          {#if info.addressType}<span class="faint">{info.addressType === 'random' ? t('random (BLE)') : t('public')}</span>{/if}
        </dd>
      </div>
      <div><dt>{t('Type')}</dt><dd>{kind}</dd></div>
      {#if info.class}
        <div>
          <dt>{t('Class')}</dt>
          <dd><span class="mono">{hex(info.class, 6)}</span>{#if info.serviceClasses?.length}<span class="faint">{info.serviceClasses.join(', ')}</span>{/if}</dd>
        </div>
      {/if}
      <div>
        <dt>{t('Pairing')}</dt>
        <dd>
          {#if !d.paired}{t('Not paired')}
          {:else}{info.legacyPairing ? t('Legacy (PIN)') : 'Secure Simple Pairing'}{info.bonded ? ` · ${t('key stored')}` : ''}{/if}
        </dd>
      </div>
      {#if info.reconnectMode}
        <div><dt>{t('Reconnect')}</dt><dd>{reconnectLabel[info.reconnectMode] ?? info.reconnectMode}</dd></div>
      {/if}
      {#if d.rssi !== null}<div><dt>{t('Signal')}</dt><dd>{d.rssi} dBm</dd></div>{/if}
      {#if info.txPower !== null}<div><dt>{t('TX power')}</dt><dd>{info.txPower} dBm</dd></div>{/if}
      {#if adapter}<div><dt>{t('Adapter')}</dt><dd>{adapter.name} <span class="mono faint">{adapter.address}</span></dd></div>{/if}
    </dl>
  </section>

  {#if info.deviceId || info.modalias}
    <section class="card">
      <h3 class="pad-h">{t('Device ID')}</h3>
      <dl class="facts">
        {#if info.deviceId}
          {@const id = info.deviceId}
          <div><dt>{t('ID source')}</dt><dd>{id.source === 'usb' ? 'USB-IF' : 'Bluetooth SIG'}</dd></div>
          <div>
            <dt>{t('Vendor')}</dt>
            <dd><span class="mono">{id.vendorId}</span>{#if id.vendorName}<span>{id.vendorName}</span>{/if}</dd>
          </div>
          <div>
            <dt>{t('Product')}</dt>
            <dd><span class="mono">{id.productId}</span>{#if id.productName}<span>{id.productName}</span>{/if}</dd>
          </div>
          <div><dt>{t('Version')}</dt><dd class="mono">{id.version}</dd></div>
        {/if}
        <div><dt>Modalias</dt><dd class="mono">{info.modalias}</dd></div>
      </dl>
      {#if idMismatch}
        <div class="notice small-notice">
          <Icon name="info" size={16} />
          <span>
            {t("This ID is reported by the device and may differ from its brand. Many keyboards report Apple's vendor ID while in Mac mode so that macOS-specific keys work.")}
          </span>
        </div>
      {/if}
    </section>
  {/if}

  <section class="card">
    <h3 class="pad-h">{t('Profiles & services')} <span class="faint count">{(info.profiles ?? []).length}</span></h3>
    {#if info.profiles?.length}
      <ul class="profiles">
        {#each info.profiles as p (p.uuid)}
          <li title={p.uuid}>
            <span>{p.name}</span>
            <span class="mono faint">{p.short ? '0x' + p.short.toUpperCase() : p.uuid.slice(0, 8) + '…'}</span>
          </li>
        {/each}
      </ul>
    {:else}
      <div class="empty">{t('The device has not advertised its services yet.')}</div>
    {/if}
    {#if info.interfaces?.length}
      <div class="ifaces faint">BlueZ: {info.interfaces.join(', ')}</div>
    {/if}
  </section>

  {#if d.paired}
    <section class="card pad span-2 danger-zone">
      <div class="row-main">
        <div class="row-title">{t('Remove pairing')}</div>
        <div class="row-sub">{t('The device must be paired again (in pairing mode) before it can be used.')}</div>
      </div>
      {#if confirmRemove}
        <span class="muted">{t('Are you sure?')}</span>
        <button class="btn" onclick={() => (confirmRemove = false)}>{t('Cancel')}</button>
        <button class="btn danger" onclick={remove}><Icon name="trash" size={16} />{t('Remove')}</button>
      {:else}
        <button class="btn danger" disabled={!!busy} onclick={() => (confirmRemove = true)}>
          <Icon name="trash" size={16} />{t('Remove pairing')}
        </button>
      {/if}
    </section>
  {/if}

  <p class="path mono faint span-2">{d.path}</p>
</div>

<style>
  .back {
    margin: -6px 0 10px -10px;
    color: var(--text-2);
  }
  .back-chev {
    display: grid;
    transform: rotate(90deg);
  }
  .head {
    display: flex;
    gap: 16px;
    align-items: center;
    padding: 18px 20px;
  }
  .big-icon {
    flex: none;
    width: 60px;
    height: 60px;
    border-radius: 16px;
    display: grid;
    place-items: center;
    background: var(--surface-2);
    color: var(--text-2);
  }
  .big-icon.on {
    color: var(--accent);
  }
  .head-main {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .title-row {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  h2 {
    margin: 0;
    font-size: 20px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .badges {
    margin-top: 2px;
  }
  .alias-form {
    display: flex;
    gap: 6px;
    max-width: 460px;
  }
  .head-actions {
    flex: none;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 14px;
    margin-top: 14px;
    align-items: start;
  }
  .span-2 {
    grid-column: 1 / -1;
  }
  @media (max-width: 900px) {
    .grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }

  h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 700;
  }
  .pad {
    padding: 16px 18px;
  }
  .pad-h {
    padding: 14px 16px 6px;
  }
  .sec-head {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 10px;
  }
  .small {
    font-size: 12px;
  }
  .count {
    font-weight: 500;
    margin-left: 4px;
  }

  .bat-top {
    display: flex;
    gap: 18px;
    align-items: center;
    margin: 10px 0 14px;
  }
  .bat-big {
    font-size: 40px;
    font-weight: 700;
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .bat-big span {
    font-size: 18px;
    color: var(--text-3);
    margin-left: 2px;
  }
  .bat-big.warn {
    color: var(--warn);
  }
  .bat-big.danger {
    color: var(--danger);
  }
  .bat-meter {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .sub-title {
    font-size: 12px;
    font-weight: 600;
    color: var(--text-3);
    margin: 4px 0 10px;
  }

  .setting {
    min-height: 56px;
  }
  .vol-row {
    align-items: flex-start;
    padding-top: 14px;
  }
  .vol-row .row-icon {
    margin-top: 2px;
  }
  .vol-note {
    margin: 0;
    padding: 0 16px 14px;
  }
  .profile {
    width: 100%;
    border: none;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    min-height: 56px;
    cursor: pointer;
  }
  .profile:hover:not(:disabled) {
    background: var(--surface-2);
  }
  .profile[aria-checked='true'] {
    cursor: default;
    background: var(--accent-soft);
  }
  .profile:disabled {
    cursor: progress;
  }
  .danger-switch[aria-checked='true'] {
    background: var(--danger);
  }

  .copy {
    border: none;
    background: none;
    padding: 0;
    color: var(--text);
    text-decoration: underline dotted var(--text-3);
    text-underline-offset: 3px;
  }
  .copy:hover {
    color: var(--accent);
  }
  .small-notice {
    margin: 0 16px 14px;
    font-size: 12.5px;
  }

  .profiles {
    list-style: none;
    margin: 0;
    padding: 4px 16px 10px;
    display: flex;
    flex-direction: column;
  }
  .profiles li {
    display: flex;
    justify-content: space-between;
    gap: 10px;
    padding: 6px 0;
    font-size: 13px;
  }
  .profiles li + li {
    border-top: 1px solid var(--border);
  }
  .ifaces {
    padding: 0 16px 14px;
    font-size: 12px;
  }

  .danger-zone {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .path {
    margin: 0 4px;
    font-size: 11.5px;
    user-select: text;
  }
</style>
