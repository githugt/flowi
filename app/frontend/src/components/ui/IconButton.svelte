<script lang="ts">
  import type { HTMLButtonAttributes } from 'svelte/elements'
  import Icon from '../display/Icon.svelte'

  // An icon on its own: 24px, no outline until hovered, and a label that is not optional (it is the name a screen
  // reader says, and the tooltip unless hint gives a longer one, such as why the button is off). danger turns red on
  // hover, for what removes things; stop is a solid red square, for what ends something live.
  type Props = Omit<HTMLButtonAttributes, 'aria-label' | 'title'> & { icon: string; label: string; hint?: string; danger?: boolean; stop?: boolean; size?: 'xs' | 'sm' | 'md' | 'lg' | number; filled?: boolean }
  let { icon, label, hint, danger = false, stop = false, size = 'sm', filled = false, ...rest }: Props = $props()
</script>

<button class="iconbtn" class:danger class:stop aria-label={label} title={hint ?? label} {...rest}><Icon name={icon} {size} {filled} /></button>

<style>
  .iconbtn { display: inline-grid; place-items: center; width: 24px; height: 24px; padding: 0; flex: none; border: 0; border-radius: var(--r-md); background: none; color: var(--muted); font: inherit; }
  .iconbtn:hover:not(:disabled) { color: var(--text); background: var(--tint-hover); }
  .danger:hover:not(:disabled) { color: var(--fail-text); background: var(--fail-t); }
  /* A stop is the one icon that is a solid button: it ends something live, and must not be passed over. */
  .stop:not(:disabled) { background: var(--stop-fill); color: var(--on-stop); }
  .stop:hover:not(:disabled) { background: color-mix(in srgb, var(--stop-fill) 85%, black); color: var(--on-stop); }
  .iconbtn:disabled { opacity: var(--op-disabled); }
</style>
