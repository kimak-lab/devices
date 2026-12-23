<script lang="ts">
  import { onMount } from 'svelte';
  import { Browser } from '@wailsio/runtime';
  import * as settings from '../../bindings/devices/internal/settings';
  import * as updates from '../../bindings/devices/internal/update';
  import Icon from '../lib/Icon.svelte';
  import Select from '../lib/Select.svelte';
  import { licenseURL, releaseURL, repositoryURL } from '../lib/links';
  import { app, run, showSettings } from '../lib/store.svelte';
  import { setTheme, theme, type Theme } from '../lib/theme.svelte';
  import { ago } from '../lib/time';
  import { restart, restartToUpdate } from '../lib/update.svelte';
  import { t } from '../lib/i18n.svelte';

  const svc = settings.Service;

  let saving = $state(false);
  let now = $state(Date.now());

  const st = $derived(app.settings);
  const up = $derived(app.update);
  const installed = $derived(app.version === 'dev' ? t('Development build') : t('Version {version}', { version: app.version }));

  const languages = $derived([
    { value: 'system', label: t('System') },
    { value: 'en', label: 'English' },
    { value: 'id', label: 'Bahasa Indonesia' },
  ]);

  const themes = $derived<{ value: Theme; label: string }[]>([
    { value: 'system', label: t('System') },
    { value: 'light', label: t('Light') },
    { value: 'dark', label: t('Dark') },
  ]);

  const levels = $derived(
    [...new Set([10, 15, 20, 30, st?.lowBattery ?? 15])]
      .sort((a, b) => a - b)
      .map((n) => ({ value: `${n}`, label: `${n}%` })),
  );

  async function reload() {
    showSettings(await svc.GetState());
  }

  onMount(() => {
    // The login entry can also be changed outside the app.
    run(reload);
    const clock = setInterval(() => (now = Date.now()), 30_000);
    return () => clearInterval(clock);
  });

  // Saves a setting, then shows what is really stored, even after an error.
  async function save(fn: () => Promise<void>) {
    saving = true;
    await run(fn);
    await run(reload);
    saving = false;
  }

  async function toggleAutoUpdate() {
    const enabled = !st?.autoUpdate;
    await save(() => svc.SetAutoUpdate(enabled));
    // Download a version that was waiting for this.
    if (enabled && app.settings?.autoUpdate) await run(() => updates.Service.Check());
  }

  function updateTitle(u: updates.State): string {
    if (u.ready) return t('Version {version} is ready', { version: u.version });
    if (u.busy === 'checking') return t('Checking for updates…');
    if (u.busy === 'downloading') return t('Downloading version {version}…', { version: u.version });
    if (u.version) return t('Version {version} is available', { version: u.version });
    return u.checkedAt ? t('Up to date') : t('Not checked yet');
  }

  const open = (url: string) => run(() => Browser.OpenURL(url));
</script>

{#if !st || !up}
  <div class="empty">{t('Loading…')}</div>
{:else}
  <div class="section-title">{t('General')}</div>
  <div class="card list">
    <div class="row">
      <div class="row-icon" class:on={st.launchAtLogin}><Icon name="power" /></div>
      <div class="row-main">
        <div class="row-title">{t('Launch at login')}</div>
        <div class="row-sub">{t('Open Device Manager when you log in')}</div>
      </div>
      <button
        class="switch"
        role="switch"
        aria-checked={st.launchAtLogin}
        aria-label={t('Launch at login')}
        disabled={saving}
        onclick={() => save(() => svc.SetLaunchAtLogin(!st.launchAtLogin))}
      ></button>
    </div>
    <div class="row">
      <div class="row-icon" class:on={st.closeToTray}><Icon name="tray" /></div>
      <div class="row-main">
        <div class="row-title">{t('Keep running when closed')}</div>
        <div class="row-sub">{t('Closing the window leaves the app in the system tray, if your desktop has one')}</div>
      </div>
      <button
        class="switch"
        role="switch"
        aria-checked={st.closeToTray}
        aria-label={t('Keep running when closed')}
        disabled={saving}
        onclick={() => save(() => svc.SetCloseToTray(!st.closeToTray))}
      ></button>
    </div>
  </div>

  <div class="section-title">{t('Notifications')}</div>
  <div class="card list">
    <div class="row">
      <div class="row-icon" class:on={st.batteryAlerts}><Icon name="bell" /></div>
      <div class="row-main">
        <div class="row-title">{t('Low battery of devices')}</div>
        <div class="row-sub">{t('Such as a mouse or headset. Your desktop warns about the laptop itself')}</div>
      </div>
      <button
        class="switch"
        role="switch"
        aria-checked={st.batteryAlerts}
        aria-label={t('Low battery of devices')}
        disabled={saving}
        onclick={() => save(() => svc.SetBatteryAlerts(!st.batteryAlerts))}
      ></button>
    </div>
    <div class="row">
      <div class="row-icon"><Icon name="battery" /></div>
      <div class="row-main">
        <div class="row-title">{t('Low battery level')}</div>
        <div class="row-sub">{t('Also used for the warnings on Home')}</div>
      </div>
      <Select
        label={t('Low battery level')}
        value={`${st.lowBattery}`}
        options={levels}
        onchange={(v) => save(() => svc.SetLowBattery(Number(v)))}
      />
    </div>
  </div>

  <div class="section-title">{t('Appearance')}</div>
  <div class="card list">
    <div class="row">
      <div class="row-icon"><Icon name="globe" /></div>
      <div class="row-main">
        <div class="row-title">{t('Language')}</div>
        <div class="row-sub">{t('Follow the system, or always use one language')}</div>
      </div>
      <Select
        label={t('Language')}
        value={st.language}
        options={languages}
        onchange={(v) => save(() => svc.SetLanguage(v))}
      />
    </div>
    <div class="row">
      <div class="row-icon"><Icon name="palette" /></div>
      <div class="row-main">
        <div class="row-title">{t('Theme')}</div>
        <div class="row-sub">{t('Follow the system, or always use one theme')}</div>
      </div>
      <Select label={t('Theme')} value={theme.choice} options={themes} onchange={(t) => setTheme(t as Theme)} />
    </div>
  </div>

  <div class="section-title">{t('Updates')}</div>
  {#if !up.supported}
    <div class="notice glass"><Icon name="info" />{t('This build does not check for updates.')}</div>
  {:else}
    <div class="card list">
      <div class="row">
        <div class="row-icon" class:on={!!up.version}><Icon name="refresh" /></div>
        <div class="row-main" role="status">
          <div class="row-title update-title">{updateTitle(up)}</div>
          <div class="row-sub">
            {#if up.ready}
              <span>{t('It will be installed when you quit')}</span>
            {:else}
              <span>{t('{version} installed', { version: installed })}</span>
              {#if up.checkedAt}<span class="faint">{t('Checked {time}', { time: ago(up.checkedAt, now) })}</span>{/if}
            {/if}
          </div>
        </div>
        <div class="row-actions">
          {#if up.ready}
            <button class="btn primary" disabled={restart.busy} onclick={restartToUpdate}>
              {restart.busy ? t('Restarting…') : t('Restart now')}
            </button>
          {:else if up.busy}
            <button class="btn" disabled>
              <Icon name="loader" size={16} class="spin" />{up.busy === 'downloading' ? t('Downloading…') : t('Checking…')}
            </button>
          {:else}
            <button class="btn" onclick={() => run(() => updates.Service.Check())}>{t('Check now')}</button>
            {#if up.version && up.selfManaged}
              <button class="btn primary" onclick={() => run(() => updates.Service.Download())}>
                <Icon name="download" size={16} />{t('Download')}
              </button>
            {:else if up.version}
              <button class="btn primary" onclick={() => open(up.url)}>{t('View release')}</button>
            {/if}
          {/if}
        </div>
      </div>

      {#if up.selfManaged}
        <div class="row">
          <div class="row-icon" class:on={st.autoUpdate}><Icon name="download" /></div>
          <div class="row-main">
            <div class="row-title">{t('Automatic updates')}</div>
            <div class="row-sub">
              {st.autoUpdate
                ? t('New versions are downloaded in the background')
                : t('You are told about new versions, and choose when to download them')}
            </div>
          </div>
          <button
            class="switch"
            role="switch"
            aria-checked={st.autoUpdate}
            aria-label={t('Automatic updates')}
            disabled={saving}
            onclick={toggleAutoUpdate}
          ></button>
        </div>
      {/if}
    </div>
  {/if}

  <div class="section-title">{t('About')}</div>
  <div class="card list">
    <div class="row">
      <div class="row-icon"><Icon name="info" /></div>
      <div class="row-main">
        <div class="row-title">Device Manager</div>
        <div class="row-sub">
          <span>{installed}</span>
          <button class="link" title={t('View the license')} onclick={() => open(licenseURL)}>Apache License 2.0</button>
        </div>
      </div>
      <div class="row-actions">
        {#if app.version && app.version !== 'dev'}
          <button class="btn" onclick={() => open(releaseURL(app.version))}>{t('Release notes')}</button>
        {/if}
        <button class="btn" onclick={() => open(repositoryURL)}>GitHub</button>
      </div>
    </div>
  </div>
{/if}

<style>
  /* Wraps next to two buttons in a narrow window, instead of being cut off. */
  .update-title {
    white-space: normal;
  }
</style>
