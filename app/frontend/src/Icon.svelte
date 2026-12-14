<script lang="ts">
  // Small stroke icons (24x24 grid), drawn from lib/icons so the window needs no icon font.
  import { iconPath } from './lib/icons'
  // Below 13 px a 1.6 stroke is under a pixel and a half and blurs, so small icons are drawn at 2.
  // `filled` fills the shape with the current colour (a star that is on).
  let { name, size = 16, filled = false }: { name: string; size?: number; filled?: boolean } = $props()
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" stroke-width={size <= 12 ? 2 : 1.6} stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
  <path d={iconPath(name)} />
</svg>
