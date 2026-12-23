<script lang="ts">
  import { Browser } from '@wailsio/runtime';
  import * as updates from '../../bindings/devices/internal/update';
  import { run } from './store.svelte';
  import { restart, restartToUpdate } from './update.svelte';
  import { t } from './i18n.svelte';

  let { update }: { update: updates.State } = $props();
</script>

<div class="update" role="status">
  <div class="title">{t(update.ready ? 'Version {version} is ready' : 'Version {version} is available', { version: update.version })}</div>
  {#if update.ready}
    <p>{t('It will be installed when you quit.')}</p>
    <button class="btn primary" disabled={restart.busy} onclick={restartToUpdate}>
      {restart.busy ? t('Restarting…') : t('Restart now')}
    </button>
  {:else if update.selfManaged}
    <button class="btn primary" disabled={!!update.busy} onclick={() => run(() => updates.Service.Download())}>
      {update.busy === 'downloading' ? t('Downloading…') : t('Download')}
    </button>
  {:else}
    <p>{t('Install it the same way you installed this version.')}</p>
    <button class="btn" onclick={() => run(() => Browser.OpenURL(update.url))}>{t('View release')}</button>
  {/if}
</div>

<style>
  .update {
    padding: 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .title {
    font-weight: 600;
  }
  p {
    margin: 0;
    font-size: 12.5px;
    color: var(--text-2);
  }
  .btn {
    justify-content: center;
  }
</style>
