<script lang="ts">
  import * as bluetooth from '../../bindings/devices/internal/bluetooth';
  import Icon from './Icon.svelte';
  import { app } from './store.svelte';

  let { prompt }: { prompt: bluetooth.PairingPrompt } = $props();

  let value = $state('');

  const info = $derived.by(() => {
    switch (prompt.kind) {
      case 'confirm':
        return { title: 'Konfirmasi kode pairing', text: 'Pastikan kode di bawah sama dengan yang tampil di perangkat.' };
      case 'authorize':
        return { title: 'Izinkan pairing?', text: 'Perangkat ini meminta izin untuk di-pair dengan laptop Anda.' };
      case 'display':
        return { title: 'Ketik kode ini di perangkat', text: 'Ketik kode berikut pada perangkat, lalu tekan Enter jika itu keyboard.' };
      case 'enter-pin':
        return { title: 'Masukkan PIN', text: 'Masukkan PIN perangkat (sering kali 0000 atau 1234, cek manualnya).' };
      default:
        return { title: 'Masukkan passkey', text: 'Masukkan passkey 6 digit yang tampil di perangkat.' };
    }
  });

  const needsAnswer = $derived(prompt.kind !== 'display');
  const needsInput = $derived(prompt.kind === 'enter-pin' || prompt.kind === 'enter-passkey');

  function answer(accept: boolean) {
    bluetooth.Service.RespondPairing(prompt.id, accept, value.trim());
    app.pairing = null;
  }

  function cancel() {
    if (needsAnswer) {
      answer(false);
    } else {
      bluetooth.Service.CancelPairing(prompt.devicePath).catch(() => {});
      app.pairing = null;
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') cancel();
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="backdrop">
  <div class="dialog card" role="dialog" aria-modal="true" aria-labelledby="pair-title">
    <div class="head">
      <div class="row-icon on"><Icon name="bluetooth" /></div>
      <div>
        <div id="pair-title" class="title">{info.title}</div>
        <div class="muted">{prompt.deviceName}</div>
      </div>
    </div>

    <p class="muted">{info.text}</p>

    {#if prompt.code}
      <div class="code mono">{prompt.code}</div>
    {/if}

    {#if needsInput}
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type="text"
        bind:value
        autofocus
        inputmode={prompt.kind === 'enter-passkey' ? 'numeric' : 'text'}
        placeholder={prompt.kind === 'enter-passkey' ? '000000' : 'PIN'}
        onkeydown={(e) => e.key === 'Enter' && value.trim() && answer(true)}
      />
    {/if}

    <div class="actions">
      {#if needsAnswer}
        <button class="btn" onclick={() => answer(false)}>Tolak</button>
        <button class="btn primary" disabled={needsInput && !value.trim()} onclick={() => answer(true)}>
          <Icon name="check" size={16} />
          {prompt.kind === 'confirm' ? 'Kode cocok' : 'Lanjutkan'}
        </button>
      {:else}
        <button class="btn" onclick={cancel}>Batalkan pairing</button>
      {/if}
    </div>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.4);
    display: grid;
    place-items: center;
    z-index: 40;
    animation: fade 0.15s ease-out;
  }
  .dialog {
    width: min(420px, calc(100vw - 32px));
    padding: 22px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }
  .head {
    display: flex;
    gap: 12px;
    align-items: center;
  }
  .title {
    font-weight: 700;
    font-size: 16px;
  }
  p {
    margin: 0;
  }
  .code {
    font-size: 34px;
    letter-spacing: 0.18em;
    text-align: center;
    padding: 14px;
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    font-weight: 600;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
</style>
