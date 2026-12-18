<script lang="ts">
  // Small stroke icons (24x24 grid), drawn from lib/ui/icons so the window needs no icon font.
  import { iconPath } from '$lib/ui/icons'
  // `size` is a step of the scale (app.css --ic-xs 12, --ic-sm 14, --ic-md 16, --ic-lg 20) or a number of pixels.
  // Below 13 px a 1.6 stroke is under a pixel and a half and blurs, so the smallest step is drawn at 2.
  // `filled` fills the shape with the current colour (a star that is on). `stroke` is the line width when the step's is not right for the mark.
  let { name, size = 'md', filled = false, stroke }: { name: string; size?: 'xs' | 'sm' | 'md' | 'lg' | number; filled?: boolean; stroke?: number } = $props()
  const px = $derived(typeof size === 'number' ? size : { xs: 12, sm: 14, md: 16, lg: 20 }[size])
</script>

<!-- Width and height are attributes as well as the token classes: inside another SVG (the canvas cards) WebKit sizes a
     nested <svg> by its attributes only. -->
<svg class="ic {typeof size === 'string' ? size : ''}" width={px} height={px} viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width={stroke ?? (px <= 12 ? 2 : 1.6)} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d={iconPath(name)} />
</svg>
<style>
  .ic { flex: none; }
  .xs { width: var(--ic-xs); height: var(--ic-xs); }
  .sm { width: var(--ic-sm); height: var(--ic-sm); }
  .md { width: var(--ic-md); height: var(--ic-md); }
  .lg { width: var(--ic-lg); height: var(--ic-lg); }
</style>
