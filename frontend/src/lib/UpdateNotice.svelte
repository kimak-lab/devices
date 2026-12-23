<script lang="ts">
  import { Browser } from '@wailsio/runtime';
  import * as updates from '../../bindings/devices/internal/update';
  import { run } from './store.svelte';

  let { update }: { update: updates.State } = $props();
  let restarting = $state(false);

  async function restart() {
    restarting = true;
    // On success the app quits, so this only continues after an error.
    await run(async () => {
      try {
        await updates.Service.Restart();
      } catch (err) {
        restarting = false;
        throw err;
      }
    });
  }
</script>

<div class="update" role="status">
  <div class="title">Version {update.version} {update.ready ? 'is ready' : 'is available'}</div>
  {#if update.ready}
    <p>It will be installed when you quit.</p>
    <button class="btn primary" disabled={restarting} onclick={restart}>
      {restarting ? 'Restarting…' : 'Restart now'}
    </button>
  {:else}
    <p>Install it the same way you installed this version.</p>
    <button class="btn" onclick={() => run(() => Browser.OpenURL(update.url))}>View release</button>
  {/if}
</div>

<style>
  .update {
    margin-top: auto;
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
