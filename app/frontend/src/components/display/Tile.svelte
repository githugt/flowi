<script lang="ts">
  import Icon from './Icon.svelte'

  // A coloured square with a mark: what kind of thing a card or row is (toolkit.css `.tile`).
  let { icon, tone, size = 36 }: { icon: string; tone: string; size?: number } = $props()
</script>

<span class="tile" style:--c={tone} style:width="{size}px" style:height="{size}px"><Icon name={icon} size={Math.round(size * 0.52)} stroke={1.8} /></span>
