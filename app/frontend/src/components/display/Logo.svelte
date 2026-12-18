<script lang="ts">
  // The flowi mark: the app icon's tile (a white lowercase f whose crossbar is three bars: pink, amber and sky), drawn from the
  // same art as build/appicon.svg. It keeps its brand colours in every theme.
  // Before: a crimson tile with a white Fi and a yellow dot.
  let { size = 20 }: { size?: number } = $props()
  // Each copy clips with its own id: copies on one page must not share one.
  const clip = `logo-tile-${Math.random().toString(36).slice(2)}`
</script>

<svg width={size} height={size} viewBox="0 0 100 100" aria-hidden="true">
  <defs><clipPath id={clip}><rect width="100" height="100" rx="22.4" /></clipPath></defs>
  <g clip-path={`url(#${clip})`}>
    <rect class="tile" width="100" height="100" />
    <path class="ink" d="M46.67 83.33V37.78C46.67 25.56 55.56 18.89 72.22 20" fill="none" stroke-width="11.1" stroke-linecap="round" />
    <g fill="none" stroke-width="7.2" stroke-linecap="round">
      <path class="bar1" d="M25.56 46.67H68.89" />
      <path class="bar2" d="M25.56 57.22H62.22" />
      <path class="bar3" d="M25.56 67.78H55.56" />
    </g>
  </g>
</svg>

<style>
  .tile { fill: var(--brand-tile); }
  .ink { stroke: var(--brand-ink); }
  .bar1 { stroke: var(--brand-bar-1); }
  .bar2 { stroke: var(--brand-bar-2); }
  .bar3 { stroke: var(--brand-bar-3); }
</style>
