<script lang="ts">
  import { Clipboard } from '@wailsio/runtime';
  import * as bluetooth from '../../bindings/devices/internal/bluetooth';
  import * as power from '../../bindings/devices/internal/power';
  import * as audio from '../../bindings/devices/internal/audio';
  import BatteryHistory from '../lib/BatteryHistory.svelte';
  import VolumeControl from '../lib/VolumeControl.svelte';
  import Icon, { bluezIcon } from '../lib/Icon.svelte';
  import { profileHint, profileKind, profileLabel } from '../lib/audio';
  import { audioCard, batteryInfo, batteryLevel } from '../lib/bt';
  import { app, run, toast } from '../lib/store.svelte';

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

  // Muat ulang riwayat setiap kali UPower melaporkan pembaruan baterai.
  $effect(() => {
    const path = upowerPath;
    void upowerUpdated;
    if (!path) {
      history = [];
      return;
    }
    power.Service.GetHistory(path, HISTORY_HOURS)
      .then((h) => (history = h))
      .catch(() => (history = []));
  });

  // Card PipeWire untuk headset/speaker; null untuk perangkat non-audio.
  const card = $derived(audioCard(d));
  // Profil yang bisa dipilih, urut prioritas (dari backend), "Mati" di akhir.
  const profiles = $derived.by(() => {
    if (!card) return [];
    const list = (card.profiles ?? []).filter((p) => p.available || p.name === card.activeProfile);
    return [...list.filter((p) => p.name !== 'off'), ...list.filter((p) => p.name === 'off')];
  });

  // Output dan mikrofon milik card ini (berubah mengikuti profil aktif).
  const sinks = $derived(card ? (app.audio?.sinks ?? []).filter((n) => n.card === card.name) : []);
  const sources = $derived(card ? (app.audio?.sources ?? []).filter((n) => n.card === card.name) : []);

  function makeDefault(kind: 'sink' | 'source', n: audio.Node) {
    act(
      '',
      () => (kind === 'sink' ? audio.Service.SetDefaultSink(n.name) : audio.Service.SetDefaultSource(n.name)),
      `${d.name} jadi ${kind === 'sink' ? 'output' : 'input'} utama`,
    );
  }

  const profileIcon = { a2dp: 'headphones', hfp: 'mic', off: 'power', '': 'speaker' } as const;

  function setProfile(c: audio.Card, p: audio.Profile) {
    if (p.name === c.activeProfile) return;
    act('Mengganti profil…', () => audio.Service.SetCardProfile(c.name, p.name), `Profil: ${profileLabel(p)}`);
  }

  const kind = $derived([info.majorClass, info.minorClass].filter(Boolean).join(' · ') || 'Tidak diketahui');

  // Nama vendor dari ID tidak cocok dengan nama perangkat, mis. Keychron dalam
  // mode Mac yang melapor sebagai keyboard Apple.
  const idMismatch = $derived.by(() => {
    const v = info.deviceId?.vendorName;
    if (!v) return false;
    const brand = v.split(/[\s,]/)[0].toLowerCase();
    return !d.name.toLowerCase().includes(brand) && !info.name.toLowerCase().includes(brand);
  });

  const reconnectLabel: Record<string, string> = {
    none: 'Tidak menyambung ulang otomatis',
    host: 'Laptop yang menyambung ulang',
    device: 'Perangkat yang menyambung ulang',
    any: 'Laptop atau perangkat',
  };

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
    await act('', () => bt.SetAlias(d.path, v), v ? 'Nama diganti' : 'Nama dikembalikan ke nama asli');
  }

  async function remove() {
    confirmRemove = false;
    await act('Menghapus…', () => bt.Remove(d.path), `${d.name} dihapus`);
    onBack();
  }

  async function copy(text: string) {
    try {
      await Clipboard.SetText(text);
      toast('Disalin ke clipboard');
    } catch {
      toast('Gagal menyalin', 'error');
    }
  }

  function hex(n: number, width: number) {
    return '0x' + n.toString(16).toUpperCase().padStart(width, '0');
  }
</script>

<button class="back btn ghost" onclick={onBack}>
  <span class="back-chev"><Icon name="chevron" size={16} /></span>Semua perangkat
</button>

<!-- ===== Kepala ===== -->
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
        <input type="text" bind:value={aliasDraft} autofocus maxlength="248" aria-label="Nama perangkat"
          onkeydown={(e) => e.key === 'Escape' && (editing = false)} />
        <button class="btn primary" type="submit"><Icon name="check" size={16} />Simpan</button>
        <button class="btn" type="button" onclick={() => (editing = false)}>Batal</button>
      </form>
      {#if info.name && aliasDraft.trim() !== info.name}
        <button class="link" type="button" onclick={() => (aliasDraft = '')}>
          Kosongkan untuk kembali ke nama asli "{info.name}"
        </button>
      {/if}
    {:else}
      <div class="title-row">
        <h2>{d.name}</h2>
        <button class="btn ghost icon-only" title="Ganti nama" onclick={startEdit} disabled={!!busy}>
          <Icon name="pencil" size={16} />
        </button>
      </div>
      {#if info.name && info.name !== d.name}
        <div class="faint">Nama asli: {info.name}</div>
      {/if}
    {/if}
    <div class="row-sub badges">
      {#if busy}
        <span class="badge accent"><Icon name="loader" size={12} class="spin" />{busy}</span>
      {:else if d.connected}
        <span class="badge ok">Terhubung</span>
      {:else if d.paired}
        <span class="badge">Tidak terhubung</span>
      {:else}
        <span class="badge">Belum di-pair</span>
      {/if}
      {#if d.blocked}<span class="badge danger">Diblokir</span>{/if}
      <span>{kind}</span>
    </div>
  </div>
  <div class="head-actions">
    {#if d.connected}
      <button class="btn" disabled={!!busy} onclick={() => act('Memutus…', () => bt.Disconnect(d.path))}>
        <Icon name="unlink" size={16} />Putuskan
      </button>
    {:else if d.paired}
      <button class="btn primary" disabled={!!busy || !adapter?.powered || d.blocked}
        onclick={() => act('Menghubungkan…', () => bt.Connect(d.path), `${d.name} terhubung`)}>
        <Icon name="link" size={16} />Hubungkan
      </button>
    {:else}
      <button class="btn primary" disabled={!!busy || !adapter?.powered}
        onclick={() => act('Pairing…', () => bt.Pair(d.path), `${d.name} berhasil di-pair`)}>Pair</button>
    {/if}
  </div>
</div>

<div class="grid">
  <!-- ===== Baterai ===== -->
  {#if battery}
    {@const lvl = batteryLevel(battery.percentage)}
    <section class="card pad span-2">
      <div class="sec-head">
        <h3>Baterai</h3>
        <span class="faint small">
          {battery.source === 'bluez' ? 'Dilaporkan lewat BlueZ (Battery1)' : 'Dilaporkan lewat HID ke UPower'}
        </span>
      </div>
      <div class="bat-top">
        <div class="bat-big {lvl}">{battery.percentage}<span>%</span></div>
        <div class="bat-meter">
          <div class="meter"><div class="fill {lvl}" style="width: {battery.percentage}%"></div></div>
          {#if battery.upower?.state === 'fully-charged'}
            <span class="faint small">Terisi penuh</span>
          {:else if battery.upower?.state === 'charging'}
            <span class="faint small">Mengisi daya</span>
          {/if}
        </div>
      </div>
      {#if battery.upower}
        <div class="sub-title">Riwayat 7 hari</div>
        <BatteryHistory points={history} hours={HISTORY_HOURS} />
      {/if}
    </section>
  {/if}

  <!-- ===== Volume ===== -->
  {#if sinks.length || sources.length}
    <section class="card span-2">
      <h3 class="pad-h">Volume</h3>
      <div class="list">
        {#each [...sinks.map((n) => ['sink', n] as const), ...sources.map((n) => ['source', n] as const)] as [k, n] (n.name)}
          <div class="row vol-row">
            <div class="row-icon" class:on={n.isDefault}><Icon name={k === 'sink' ? 'headphones' : 'mic'} size={18} /></div>
            <div class="row-main">
              <div class="row-sub">
                <span class="row-title">{k === 'sink' ? 'Output' : 'Mikrofon'}</span>
                {#if n.isDefault}
                  <span class="badge accent">Utama</span>
                {:else}
                  <button class="link" disabled={!!busy} onclick={() => makeDefault(k, n)}>
                    Jadikan {k === 'sink' ? 'output' : 'input'} utama
                  </button>
                {/if}
              </div>
              <VolumeControl kind={k} node={n} />
            </div>
          </div>
        {/each}
      </div>
      {#if sinks.some((n) => !n.isDefault)}
        <p class="faint small vol-note">
          Tombol volume di keyboard dan panel desktop hanya mengatur output utama.
        </p>
      {/if}
    </section>
  {/if}

  <!-- ===== Profil audio ===== -->
  {#if card && profiles.length}
    <section class="card span-2">
      <div class="sec-head pad-h">
        <h3>Profil audio</h3>
        {#if profileHint(card)}<span class="faint small">{profileHint(card)}</span>{/if}
      </div>
      <div class="list" role="radiogroup" aria-label="Profil audio">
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
                    <span class="badge"><Icon name="mic" size={12} />Mikrofon</span>
                  {:else}
                    <span class="badge"><Icon name="mic-off" size={12} />Tanpa mikrofon</span>
                  {/if}
                  {#if profileKind(p.name) === 'a2dp'}<span class="faint">Kualitas tinggi</span>{/if}
                  {#if profileKind(p.name) === 'hfp'}<span class="faint">Untuk panggilan</span>{/if}
                </div>
              {/if}
            </div>
            {#if active}<span class="badge ok"><Icon name="check" size={12} />Aktif</span>{/if}
          </button>
        {/each}
      </div>
    </section>
  {/if}

  <!-- ===== Pengaturan ===== -->
  <section class="card">
    <h3 class="pad-h">Pengaturan</h3>
    <div class="list">
      <div class="row setting">
        <div class="row-main">
          <div class="row-title">Trusted</div>
          <div class="row-sub">Boleh terhubung otomatis tanpa konfirmasi</div>
        </div>
        <button class="switch" role="switch" aria-checked={d.trusted} aria-label="Trusted" disabled={!!busy || !d.paired}
          onclick={() => act('', () => bt.SetTrusted(d.path, !d.trusted))}></button>
      </div>
      {#if info.wakeAllowed !== null}
        <div class="row setting">
          <div class="row-main">
            <div class="row-title">Bangunkan laptop</div>
            <div class="row-sub">Tekan tombol di perangkat untuk keluar dari suspend</div>
          </div>
          <button class="switch" role="switch" aria-checked={info.wakeAllowed} aria-label="Bangunkan laptop" disabled={!!busy}
            onclick={() => act('', () => bt.SetWakeAllowed(d.path, !info.wakeAllowed))}></button>
        </div>
      {/if}
      <div class="row setting">
        <div class="row-main">
          <div class="row-title">Blokir</div>
          <div class="row-sub">Putuskan dan tolak semua koneksi dari perangkat ini</div>
        </div>
        <button class="switch danger-switch" role="switch" aria-checked={d.blocked} aria-label="Blokir" disabled={!!busy}
          onclick={() => act('', () => bt.SetBlocked(d.path, !d.blocked), d.blocked ? 'Blokir dicabut' : `${d.name} diblokir`)}></button>
      </div>
    </div>
  </section>

  <!-- ===== Informasi ===== -->
  <section class="card">
    <h3 class="pad-h">Informasi</h3>
    <dl class="facts">
      <div>
        <dt>Alamat</dt>
        <dd>
          <button class="copy mono" title="Salin alamat" onclick={() => copy(d.address)}>{d.address}</button>
          {#if info.addressType}<span class="faint">{info.addressType === 'random' ? 'acak (BLE)' : 'publik'}</span>{/if}
        </dd>
      </div>
      <div><dt>Jenis</dt><dd>{kind}</dd></div>
      {#if info.class}
        <div>
          <dt>Kelas</dt>
          <dd><span class="mono">{hex(info.class, 6)}</span>{#if info.serviceClasses.length}<span class="faint">{info.serviceClasses.join(', ')}</span>{/if}</dd>
        </div>
      {/if}
      <div>
        <dt>Pairing</dt>
        <dd>
          {#if !d.paired}Belum di-pair
          {:else}{info.legacyPairing ? 'Legacy (PIN)' : 'Secure Simple Pairing'}{info.bonded ? ' · kunci tersimpan' : ''}{/if}
        </dd>
      </div>
      {#if info.reconnectMode}
        <div><dt>Reconnect</dt><dd>{reconnectLabel[info.reconnectMode] ?? info.reconnectMode}</dd></div>
      {/if}
      {#if d.rssi !== null}<div><dt>Sinyal</dt><dd>{d.rssi} dBm</dd></div>{/if}
      {#if info.txPower !== null}<div><dt>Daya pancar</dt><dd>{info.txPower} dBm</dd></div>{/if}
      {#if adapter}<div><dt>Adapter</dt><dd>{adapter.name} <span class="mono faint">{adapter.address}</span></dd></div>{/if}
    </dl>
  </section>

  <!-- ===== ID perangkat ===== -->
  {#if info.deviceId || info.modalias}
    <section class="card">
      <h3 class="pad-h">ID perangkat</h3>
      <dl class="facts">
        {#if info.deviceId}
          {@const id = info.deviceId}
          <div><dt>Sumber ID</dt><dd>{id.source === 'usb' ? 'USB-IF' : 'Bluetooth SIG'}</dd></div>
          <div>
            <dt>Vendor</dt>
            <dd><span class="mono">{id.vendorId}</span>{#if id.vendorName}<span>{id.vendorName}</span>{/if}</dd>
          </div>
          <div>
            <dt>Produk</dt>
            <dd><span class="mono">{id.productId}</span>{#if id.productName}<span>{id.productName}</span>{/if}</dd>
          </div>
          <div><dt>Versi</dt><dd class="mono">{id.version}</dd></div>
        {/if}
        <div><dt>Modalias</dt><dd class="mono">{info.modalias}</dd></div>
      </dl>
      {#if idMismatch}
        <div class="notice small-notice">
          <Icon name="info" size={16} />
          <span>
            ID ini dilaporkan oleh perangkat dan bisa berbeda dari mereknya. Banyak keyboard memakai ID
            Apple saat berada di mode Mac agar tombol khusus macOS berfungsi.
          </span>
        </div>
      {/if}
    </section>
  {/if}

  <!-- ===== Profil ===== -->
  <section class="card">
    <h3 class="pad-h">Profil & layanan <span class="faint count">{info.profiles.length}</span></h3>
    {#if info.profiles.length}
      <ul class="profiles">
        {#each info.profiles as p (p.uuid)}
          <li title={p.uuid}>
            <span>{p.name}</span>
            <span class="mono faint">{p.short ? '0x' + p.short.toUpperCase() : p.uuid.slice(0, 8) + '…'}</span>
          </li>
        {/each}
      </ul>
    {:else}
      <div class="empty">Perangkat belum mengiklankan layanannya.</div>
    {/if}
    {#if info.interfaces.length}
      <div class="ifaces faint">BlueZ: {info.interfaces.join(', ')}</div>
    {/if}
  </section>

  <!-- ===== Hapus ===== -->
  {#if d.paired}
    <section class="card pad span-2 danger-zone">
      <div class="row-main">
        <div class="row-title">Hapus pairing</div>
        <div class="row-sub">Perangkat harus di-pair ulang (mode pairing) agar bisa dipakai lagi.</div>
      </div>
      {#if confirmRemove}
        <span class="muted">Yakin?</span>
        <button class="btn" onclick={() => (confirmRemove = false)}>Batal</button>
        <button class="btn danger" onclick={remove}><Icon name="trash" size={16} />Hapus</button>
      {:else}
        <button class="btn danger" disabled={!!busy} onclick={() => (confirmRemove = true)}>
          <Icon name="trash" size={16} />Hapus pairing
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
    background: var(--accent-soft);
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
      grid-template-columns: 1fr;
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
  .meter {
    height: 10px;
    border-radius: 999px;
    background: var(--accent-soft);
    overflow: hidden;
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
  .list > .row + .row {
    border-top: 1px solid var(--border);
  }
  .danger-switch[aria-checked='true'] {
    background: var(--danger);
  }

  .facts {
    margin: 0;
    padding: 4px 16px 14px;
    display: grid;
    gap: 8px;
    font-size: 13px;
  }
  .facts div {
    display: grid;
    grid-template-columns: 96px 1fr;
    gap: 10px;
  }
  dt {
    color: var(--text-3);
  }
  dd {
    margin: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 2px 10px;
    user-select: text;
    min-width: 0;
    overflow-wrap: anywhere;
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
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent);
    font-size: 12.5px;
    text-align: left;
  }
</style>
