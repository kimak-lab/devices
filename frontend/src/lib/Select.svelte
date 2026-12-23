<script lang="ts" module>
  export type SelectOption = {
    value: string;
    label: string;
    /** Secondary text under the label, e.g. why an option is disabled. */
    hint?: string;
    disabled?: boolean;
  };
</script>

<script lang="ts">
  // A themed replacement for <select>, whose list is drawn by GTK and cannot be
  // styled. It follows the ARIA "select-only combobox" pattern: focus stays on
  // the trigger and aria-activedescendant points at the highlighted option.
  import Icon from './Icon.svelte';

  let {
    value,
    options,
    label,
    onchange,
    small = false,
  }: {
    value: string;
    options: SelectOption[];
    label: string;
    onchange: (value: string) => void;
    small?: boolean;
  } = $props();

  const uid = $props.id();
  const GAP = 6;
  const EDGE = 8;
  const MAX_HEIGHT = 320;

  let trigger: HTMLButtonElement;
  let menu: HTMLDivElement;
  let open = $state(false);
  // Tracked by value, not index: the backend may replace the options while the
  // list is open.
  let active = $state('');
  let typed = '';
  let typedTimer: ReturnType<typeof setTimeout>;

  const selected = $derived(options.find((o) => o.value === value));
  const enabled = $derived(options.filter((o) => !o.disabled));
  const activeIndex = $derived(options.findIndex((o) => o.value === active));

  function show() {
    if (open) return;
    active = (selected && !selected.disabled ? selected : enabled[0])?.value ?? '';
    // The popover lives in the top layer, so cards that clip or blur their
    // content do not affect it.
    menu.showPopover();
    open = true;
    place();
    reveal(options.findIndex((o) => o.value === active));
  }

  function hide() {
    if (!open) return;
    menu.hidePopover();
    open = false;
  }

  // Opens below the trigger, or above it if there is more room there.
  function place() {
    const r = trigger.getBoundingClientRect();
    Object.assign(menu.style, { left: '0', top: '0', maxHeight: '', minWidth: `${r.width}px` });
    const below = innerHeight - r.bottom - GAP - EDGE;
    const above = r.top - GAP - EDGE;
    const wanted = Math.min(menu.scrollHeight + 2, MAX_HEIGHT);
    const up = wanted > below && above > below;
    const height = Math.min(wanted, up ? above : below);
    const width = menu.offsetWidth;
    const left = r.left + width > innerWidth - EDGE ? r.right - width : r.left;
    Object.assign(menu.style, {
      left: `${Math.max(EDGE, left)}px`,
      top: `${up ? r.top - GAP - height : r.bottom + GAP}px`,
      maxHeight: `${height}px`,
    });
  }

  // Scrolls only the list; scrollIntoView could also scroll the page.
  function reveal(index: number) {
    const el = menu.children[index] as HTMLElement | undefined;
    if (!el) return;
    const bottom = el.offsetTop + el.offsetHeight;
    if (el.offsetTop < menu.scrollTop) menu.scrollTop = el.offsetTop;
    else if (bottom > menu.scrollTop + menu.clientHeight) menu.scrollTop = bottom - menu.clientHeight;
  }

  function highlight(option: SelectOption | undefined) {
    if (!option) return;
    active = option.value;
    reveal(options.indexOf(option));
  }

  function move(step: 1 | -1) {
    const i = enabled.findIndex((o) => o.value === active);
    highlight(enabled[Math.max(0, Math.min(enabled.length - 1, i + step))]);
  }

  function choose(option: SelectOption | undefined) {
    if (!option || option.disabled) return;
    hide();
    if (option.value !== value) onchange(option.value);
  }

  // Jumps to the next option starting with the typed text. Repeating one letter
  // cycles through the options starting with it.
  function typeahead(key: string) {
    clearTimeout(typedTimer);
    typedTimer = setTimeout(() => (typed = ''), 600);
    typed += key.toLowerCase();
    const repeated = [...typed].every((c) => c === typed[0]);
    const query = repeated ? typed[0] : typed;
    const from = enabled.findIndex((o) => o.value === active) + (repeated ? 1 : 0);
    const rotated = [...enabled.slice(from), ...enabled.slice(0, from)];
    highlight(rotated.find((o) => o.label.toLowerCase().startsWith(query)));
  }

  function onkeydown(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    const isChar = e.key.length === 1 && (e.key !== ' ' || typed !== '');
    switch (e.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        if (open) move(e.key === 'ArrowDown' ? 1 : -1);
        else show();
        break;
      case 'Home':
      case 'End':
        show();
        highlight(enabled.at(e.key === 'Home' ? 0 : -1));
        break;
      case 'Escape':
        if (!open) return;
        e.stopPropagation();
        hide();
        break;
      case 'Tab':
        hide();
        return;
      default:
        if (isChar) {
          show();
          typeahead(e.key);
        } else if (e.key === 'Enter' || e.key === ' ') {
          if (open) choose(options[activeIndex]);
          else show();
        } else return;
    }
    e.preventDefault();
  }

  // The list is positioned once, so close it when the page moves under it.
  $effect(() => {
    if (!open) return;
    const onScroll = (e: Event) => {
      if (e.target !== menu) hide();
    };
    addEventListener('scroll', onScroll, true);
    addEventListener('resize', hide);
    return () => {
      removeEventListener('scroll', onScroll, true);
      removeEventListener('resize', hide);
    };
  });
</script>

<button
  bind:this={trigger}
  type="button"
  class="trigger"
  class:small
  class:open
  role="combobox"
  aria-label={label}
  title={selected?.label}
  aria-haspopup="listbox"
  aria-expanded={open}
  aria-controls="{uid}-list"
  aria-activedescendant={open && activeIndex >= 0 ? `${uid}-${activeIndex}` : undefined}
  onclick={() => {
    trigger.focus();
    if (open) hide();
    else show();
  }}
  {onkeydown}
  onblur={hide}
>
  <span class="value">{selected?.label ?? '—'}</span>
  <Icon name="chevron" size={small ? 14 : 16} />
</button>

<!-- Keyboard input is handled by the trigger, which keeps the focus. -->
<!-- svelte-ignore a11y_click_events_have_key_events -->
<div
  bind:this={menu}
  id="{uid}-list"
  class="menu"
  popover="manual"
  role="listbox"
  aria-label={label}
  tabindex="-1"
  onmousedown={(e) => e.preventDefault()}
>
  {#each options as o, i (o.value)}
    <div
      id="{uid}-{i}"
      class="option"
      class:active={o.value === active}
      role="option"
      tabindex="-1"
      aria-selected={o.value === value}
      aria-disabled={o.disabled}
      onpointermove={() => !o.disabled && (active = o.value)}
      onclick={() => choose(o)}
    >
      <span class="text">
        {o.label}
        {#if o.hint}<span class="hint">{o.hint}</span>{/if}
      </span>
      {#if o.value === value}<Icon name="check" size={15} />{/if}
    </div>
  {/each}
</div>

<style>
  .trigger {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    max-width: 280px;
    min-width: 0;
    padding: 0 8px 0 12px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--control);
    box-shadow: inset 0 1px 0 var(--glass-edge);
    font-weight: 500;
    color: var(--text);
    transition: background 0.12s, border-color 0.12s;
  }
  .trigger:hover,
  .trigger.open {
    background: var(--control-hover);
  }
  .trigger.open {
    border-color: var(--accent);
  }
  .trigger.small {
    height: 26px;
    gap: 6px;
    padding: 0 6px 0 10px;
    border-radius: 8px;
    font-size: 12.5px;
  }
  .value {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .trigger :global(.icon) {
    flex: none;
    color: var(--text-3);
    transition: transform 0.15s;
  }
  .trigger.open :global(.icon) {
    transform: rotate(180deg);
  }

  .menu {
    /* Reset the browser's popover styles; place() sets the position. */
    position: fixed;
    inset: auto;
    margin: 0;
    width: max-content;
    max-width: min(420px, calc(100vw - 16px));
    height: fit-content;
    padding: 4px;
    overflow-y: auto;
    border: 1px solid var(--glass-border);
    border-radius: 12px;
    background: var(--popover);
    box-shadow: inset 0 1px 0 var(--glass-edge), var(--shadow-pop);
    color: var(--text);
    font-size: 13px;
    font-weight: 400;
    line-height: 1.45;
  }
  .menu:popover-open {
    animation: pop 0.12s ease-out;
  }
  @keyframes pop {
    from {
      opacity: 0;
      transform: translateY(-4px);
    }
  }
  .option {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: 30px;
    padding: 5px 10px;
    border-radius: 8px;
  }
  .option.active {
    background: var(--accent-soft);
  }
  .option[aria-selected='true'] {
    font-weight: 600;
  }
  .option[aria-disabled='true'] {
    color: var(--text-3);
    opacity: 0.65;
  }
  .text {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .hint {
    display: block;
    font-size: 11.5px;
  }
  .option :global(.icon) {
    flex: none;
    color: var(--accent);
  }
</style>
