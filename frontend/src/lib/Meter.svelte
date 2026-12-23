<script lang="ts">
  import { batteryLevel } from './bt';
  import { t } from './i18n.svelte';

  let { value, height = 8 }: { value: number; height?: number } = $props();
</script>

<div
  class="meter"
  style="height: {height}px"
  role="meter"
  aria-valuenow={value}
  aria-valuemin={0}
  aria-valuemax={100}
  aria-label={t('Battery level')}
>
  <div class="fill {batteryLevel(value)}" style="width: {value}%"></div>
</div>

<style>
  .meter {
    width: 100%;
    border-radius: 999px;
    background: var(--surface-2);
    box-shadow: inset 0 0 0 1px var(--border);
    overflow: hidden;
  }
  .fill {
    height: 100%;
    border-radius: inherit;
    transition: width 0.4s ease;
  }
  .fill.ok {
    background: var(--ok-fill);
  }
  .fill.warn {
    background: var(--warn-fill);
  }
  .fill.danger {
    background: var(--danger-fill);
  }
</style>
