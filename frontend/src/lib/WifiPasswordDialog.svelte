<script lang="ts">
  import * as network from '../../bindings/devices/internal/network';
  import Icon from './Icon.svelte';
  import { errorText, toast } from './store.svelte';
  import { t } from './i18n.svelte';

  let {
    devicePath,
    target,
    onClose,
  }: { devicePath: string; target: network.Network; onClose: () => void } = $props();

  let password = $state('');
  let visible = $state(false);
  let connecting = $state(false);
  // Shown in the dialog, so that the password can be corrected right away.
  let error = $state('');

  // A WPA passphrase has at least 8 characters.
  const valid = $derived(target.security === 'wpa-psk' ? password.length >= 8 : password.length > 0);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (!valid || connecting) return;
    connecting = true;
    error = '';
    try {
      await network.Service.Connect(devicePath, target.apPath, password);
      toast(t('Connected to {name}', { name: target.ssid }));
      onClose();
    } catch (err) {
      error = errorText(err);
    }
    connecting = false;
  }

  function cancel() {
    if (connecting) network.Service.CancelConnect(devicePath).catch(() => {});
    onClose();
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') cancel();
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="backdrop">
  <div class="dialog card" role="dialog" aria-modal="true" aria-labelledby="wifi-title">
    <div class="head">
      <div class="row-icon on"><Icon name="wifi" /></div>
      <div>
        <div id="wifi-title" class="title">{t('Enter Wi-Fi password')}</div>
        <div class="muted">{target.ssid}</div>
      </div>
    </div>

    <form onsubmit={submit}>
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type={visible ? 'text' : 'password'}
        value={password}
        oninput={(e) => (password = e.currentTarget.value)}
        autofocus
        autocomplete="off"
        spellcheck="false"
        maxlength="64"
        aria-label={t('Password')}
        placeholder={t('Password')}
        disabled={connecting}
      />
      <button class="link" type="button" onclick={() => (visible = !visible)}>
        {visible ? t('Hide password') : t('Show password')}
      </button>

      {#if error}
        <div class="notice danger" role="alert"><Icon name="alert" size={16} />{error}</div>
      {/if}

      <div class="actions">
        <button class="btn" type="button" onclick={cancel}>{t('Cancel')}</button>
        <button class="btn primary" type="submit" disabled={!valid || connecting}>
          {#if connecting}
            <Icon name="loader" size={16} class="spin" />{t('Connecting…')}
          {:else}
            <Icon name="link" size={16} />{t('Connect')}
          {/if}
        </button>
      </div>
    </form>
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
    background: var(--popover);
    box-shadow: inset 0 1px 0 var(--glass-edge), var(--shadow-pop);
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
  form {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  form .link {
    align-self: flex-start;
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }
  /* Not opacity: that would turn off the dialog's blur while it runs. */
  @keyframes fade {
    from {
      background-color: transparent;
    }
  }
</style>
