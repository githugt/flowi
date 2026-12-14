<script lang="ts">
  // Small stroke icons (24x24 grid), drawn from lib/icons so the window needs no icon font.
  import { iconPath } from './lib/icons'
  // `size` is a step of the scale (app.css --ic-xs 12, --ic-sm 14, --ic-md 16, --ic-lg 20) or a number of pixels.
  // Below 13 px a 1.6 stroke is under a pixel and a half and blurs, so the smallest step is drawn at 2.
  // `filled` fills the shape with the current colour (a star that is on).
  let { name, size = 'md', filled = false }: { name: string; size?: 'xs' | 'sm' | 'md' | 'lg' | number; filled?: boolean } = $props()
  const px = $derived(typeof size === 'number' ? size : { xs: 12, sm: 14, md: 16, lg: 20 }[size])
</script>

{#if typeof size === 'number'}
  <svg width={size} height={size} viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width={px <= 12 ? 2 : 1.6} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d={iconPath(name)} />
  </svg>
{:else}
  <svg class="ic {size}" viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width={size === 'xs' ? 2 : 1.6} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d={iconPath(name)} />
  </svg>
{/if}

<style>
  .ic { flex: none; }
  .xs { width: var(--ic-xs); height: var(--ic-xs); }
  .sm { width: var(--ic-sm); height: var(--ic-sm); }
  .md { width: var(--ic-md); height: var(--ic-md); }
  .lg { width: var(--ic-lg); height: var(--ic-lg); }
</style>
