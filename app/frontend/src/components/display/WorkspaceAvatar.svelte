<script lang="ts">
  // The little character that stands for a workspace (lib/workspaces/persona.ts picks it: the one chosen for it, else one from the folder's name). Flat shapes on a
  // rounded tile in one of the spectrum colours, the tile's shape being the app icon's. Drawn on a 100 x 100 grid, and meant to read at 18 to
  // 22 px by its silhouette: ears, eyes and one accent colour. The characters keep their own colours in every theme; the tile follows the theme.
  import { personaFor } from '$lib/workspaces/persona'

  let { seed, avatar, size = 22 }: { seed: string; avatar?: string; size?: number } = $props()
  const p = $derived(personaFor(seed, avatar))
</script>

<svg class="avatar" width={size} height={size} viewBox="0 0 100 100" aria-hidden="true" data-persona={p.id} style:--tone={`var(--ic-${p.hue})`}>
  <rect class="tile" width="100" height="100" rx="22.4" />
  {#if p.id === 'robot'}
    <path d="M50 26V14" class="s-ink" stroke-width="4" stroke-linecap="round" /><circle cx="50" cy="12" r="5" class="f-amber" />
    <rect x="15" y="42" width="8" height="16" rx="3" class="f-ink" /><rect x="77" y="42" width="8" height="16" rx="3" class="f-ink" />
    <rect x="22" y="26" width="56" height="48" rx="14" class="f-white" />
    <circle cx="38" cy="48" r="6" class="f-ink" /><circle cx="62" cy="48" r="6" class="f-ink" />
    <rect x="38" y="61" width="24" height="5" rx="2.5" class="f-ink" />
    <rect x="34" y="78" width="32" height="12" rx="5" class="f-white" opacity="0.75" />
  {:else if p.id === 'cat'}
    <path d="M22 42L26 14L44 32ZM78 42L74 14L56 32Z" class="f-white" />
    <path d="M28 34L29 22L38 31ZM72 34L71 22L62 31Z" class="f-pink" />
    <ellipse cx="50" cy="58" rx="30" ry="26" class="f-white" />
    <ellipse cx="39" cy="55" rx="4" ry="5.5" class="f-ink" /><ellipse cx="61" cy="55" rx="4" ry="5.5" class="f-ink" />
    <path d="M46 64H54L50 69Z" class="f-pink" />
    <path d="M50 69Q45 75 40 71M50 69Q55 75 60 71" class="s-ink" stroke-width="2.5" stroke-linecap="round" fill="none" />
    <path d="M18 60L34 62M18 69L34 67M82 60L66 62M82 69L66 67" class="s-ink" stroke-width="2" stroke-linecap="round" />
  {:else if p.id === 'fox'}
    <path d="M50 82L18 52L22 20L42 37Q50 35 58 37L78 20L82 52Z" class="f-orange" />
    <path d="M50 82L28 58Q50 68 72 58Z" class="f-white" />
    <path d="M25 28L27 42L36 38ZM75 28L73 42L64 38Z" class="f-ink" />
    <circle cx="38" cy="50" r="4" class="f-ink" /><circle cx="62" cy="50" r="4" class="f-ink" />
    <circle cx="50" cy="78" r="4.5" class="f-ink" />
  {:else if p.id === 'owl'}
    <path d="M24 36L22 14L42 27ZM76 36L78 14L58 27Z" class="f-brown" />
    <ellipse cx="50" cy="56" rx="30" ry="32" class="f-brown" />
    <ellipse cx="50" cy="75" rx="16" ry="12" class="f-cream" />
    <circle cx="36" cy="50" r="13" class="f-white" /><circle cx="64" cy="50" r="13" class="f-white" />
    <circle cx="38" cy="51" r="6" class="f-ink" /><circle cx="62" cy="51" r="6" class="f-ink" />
    <path d="M44 58H56L50 69Z" class="f-amber" />
  {:else if p.id === 'astronaut'}
    <circle cx="50" cy="50" r="33" class="f-white" />
    <rect x="26" y="35" width="48" height="31" rx="15.5" class="f-visor" />
    <ellipse cx="40" cy="46" rx="6" ry="3" class="f-white" opacity="0.55" transform="rotate(-25 40 46)" />
    <rect x="40" y="76" width="20" height="6" rx="3" class="f-pink" />
  {:else if p.id === 'ghost'}
    <path d="M26 84V48C26 28 38 18 50 18C62 18 74 28 74 48V84L66 76L58 84L50 76L42 84L34 76Z" class="f-white" />
    <circle cx="40" cy="46" r="5" class="f-ink" /><circle cx="60" cy="46" r="5" class="f-ink" />
    <circle cx="32" cy="58" r="4" class="f-pink" opacity="0.6" /><circle cx="68" cy="58" r="4" class="f-pink" opacity="0.6" />
    <ellipse cx="50" cy="60" rx="4" ry="5" class="f-ink" />
  {:else if p.id === 'penguin'}
    <ellipse cx="24" cy="60" rx="6" ry="16" class="f-ink" transform="rotate(15 24 60)" /><ellipse cx="76" cy="60" rx="6" ry="16" class="f-ink" transform="rotate(-15 76 60)" />
    <ellipse cx="38" cy="88" rx="9" ry="4" class="f-amber" /><ellipse cx="62" cy="88" rx="9" ry="4" class="f-amber" />
    <ellipse cx="50" cy="54" rx="28" ry="34" class="f-ink" />
    <ellipse cx="50" cy="62" rx="17" ry="24" class="f-white" />
    <circle cx="41" cy="38" r="4.5" class="f-white" /><circle cx="59" cy="38" r="4.5" class="f-white" /><circle cx="42" cy="39" r="2" class="f-ink" /><circle cx="58" cy="39" r="2" class="f-ink" />
    <path d="M44 46H56L50 55Z" class="f-amber" />
  {:else if p.id === 'alien'}
    <path d="M39 20L33 8M61 20L67 8" class="s-ink" stroke-width="3" stroke-linecap="round" /><circle cx="32" cy="7" r="4" class="f-pink" /><circle cx="68" cy="7" r="4" class="f-pink" />
    <ellipse cx="50" cy="54" rx="30" ry="35" class="f-lime" />
    <ellipse cx="37" cy="50" rx="8" ry="12" class="f-ink" transform="rotate(20 37 50)" /><ellipse cx="63" cy="50" rx="8" ry="12" class="f-ink" transform="rotate(-20 63 50)" />
    <circle cx="35" cy="45" r="2.5" class="f-white" /><circle cx="61" cy="45" r="2.5" class="f-white" />
    <path d="M44 74Q50 78 56 74" class="s-ink" stroke-width="2.5" stroke-linecap="round" fill="none" />
  {:else if p.id === 'bear'}
    <circle cx="26" cy="28" r="10" class="f-bear" /><circle cx="74" cy="28" r="10" class="f-bear" />
    <circle cx="26" cy="28" r="5" class="f-bearin" /><circle cx="74" cy="28" r="5" class="f-bearin" />
    <circle cx="50" cy="54" r="30" class="f-bear" />
    <ellipse cx="50" cy="64" rx="14" ry="11" class="f-muzzle" />
    <ellipse cx="50" cy="60" rx="5" ry="3.5" class="f-ink" />
    <path d="M50 63V68M50 68Q46 71 42 68M50 68Q54 71 58 68" class="s-ink" stroke-width="2" stroke-linecap="round" fill="none" />
    <circle cx="38" cy="48" r="3.5" class="f-ink" /><circle cx="62" cy="48" r="3.5" class="f-ink" />
  {:else if p.id === 'frog'}
    <circle cx="32" cy="34" r="12" class="f-lime" /><circle cx="68" cy="34" r="12" class="f-lime" />
    <ellipse cx="50" cy="60" rx="32" ry="26" class="f-lime" />
    <circle cx="32" cy="34" r="8" class="f-white" /><circle cx="68" cy="34" r="8" class="f-white" />
    <circle cx="33" cy="35" r="4" class="f-ink" /><circle cx="67" cy="35" r="4" class="f-ink" />
    <path d="M26 62Q50 82 74 62" class="s-ink" stroke-width="3" stroke-linecap="round" fill="none" />
    <circle cx="28" cy="68" r="4" class="f-blush" opacity="0.7" /><circle cx="72" cy="68" r="4" class="f-blush" opacity="0.7" />
    <circle cx="45" cy="54" r="1.6" class="f-ink" /><circle cx="55" cy="54" r="1.6" class="f-ink" />
  {:else if p.id === 'wizard'}
    <path d="M50 6L24 52H76Z" class="f-hat" />
    <ellipse cx="50" cy="52" rx="34" ry="7" class="f-brim" />
    <path d="M50 28L52.4 33L57.8 33.7L53.8 37.5L54.8 42.9L50 40.3L45.2 42.9L46.2 37.5L42.2 33.7L47.6 33Z" class="f-amber" />
    <circle cx="50" cy="64" r="16" class="f-skin" />
    <path d="M34 68Q36 90 50 92Q64 90 66 68Q50 78 34 68Z" class="f-white" />
    <circle cx="44" cy="62" r="2.5" class="f-ink" /><circle cx="56" cy="62" r="2.5" class="f-ink" />
    <circle cx="50" cy="67" r="3" class="f-nose" />
  {:else if p.id === 'ninja'}
    <circle cx="50" cy="52" r="32" class="f-ink" />
    <rect x="20" y="42" width="60" height="20" rx="10" class="f-skin" />
    <circle cx="38" cy="53" r="3.4" class="f-ink" /><circle cx="62" cy="53" r="3.4" class="f-ink" />
    <path d="M31 46L44 50M69 46L56 50" class="s-ink" stroke-width="3" stroke-linecap="round" />
    <rect x="18" y="29" width="64" height="9" rx="4" class="f-pink" />
    <path d="M80 33L92 27M80 35L94 40" class="s-pink" stroke-width="4" stroke-linecap="round" />
  {:else if p.id === 'panda'}
    <circle cx="25" cy="27" r="11" class="f-ink" /><circle cx="75" cy="27" r="11" class="f-ink" />
    <circle cx="50" cy="55" r="31" class="f-white" />
    <ellipse cx="36" cy="52" rx="9" ry="11" class="f-ink" transform="rotate(25 36 52)" /><ellipse cx="64" cy="52" rx="9" ry="11" class="f-ink" transform="rotate(-25 64 52)" />
    <circle cx="37" cy="51" r="3" class="f-white" /><circle cx="63" cy="51" r="3" class="f-white" />
    <ellipse cx="50" cy="65" rx="6" ry="4.5" class="f-ink" />
    <path d="M50 69V73M50 73Q45 77 41 73M50 73Q55 77 59 73" class="s-ink" stroke-width="2" stroke-linecap="round" fill="none" />
  {:else if p.id === 'bunny'}
    <ellipse cx="36" cy="24" rx="9" ry="22" class="f-white" /><ellipse cx="64" cy="24" rx="9" ry="22" class="f-white" />
    <ellipse cx="36" cy="27" rx="4.5" ry="14" class="f-pink" opacity="0.7" /><ellipse cx="64" cy="27" rx="4.5" ry="14" class="f-pink" opacity="0.7" />
    <ellipse cx="50" cy="64" rx="29" ry="24" class="f-white" />
    <circle cx="39" cy="60" r="3.8" class="f-ink" /><circle cx="61" cy="60" r="3.8" class="f-ink" />
    <path d="M46 68H54L50 72.5Z" class="f-pink" />
    <path d="M50 72.5V76M50 76Q46 80 42 76M50 76Q54 80 58 76" class="s-ink" stroke-width="2" stroke-linecap="round" fill="none" />
    <circle cx="30" cy="70" r="4" class="f-blush" opacity="0.7" /><circle cx="70" cy="70" r="4" class="f-blush" opacity="0.7" />
  {:else if p.id === 'pig'}
    <path d="M24 38L16 16L40 28Z" class="f-pink" /><path d="M76 38L84 16L60 28Z" class="f-pink" />
    <ellipse cx="50" cy="56" rx="31" ry="28" class="f-blush" />
    <ellipse cx="50" cy="64" rx="15" ry="11" class="f-pink" />
    <ellipse cx="45" cy="64" rx="2.6" ry="4" class="f-ink" /><ellipse cx="55" cy="64" rx="2.6" ry="4" class="f-ink" />
    <circle cx="36" cy="47" r="3.8" class="f-ink" /><circle cx="64" cy="47" r="3.8" class="f-ink" />
  {:else if p.id === 'unicorn'}
    <path d="M26 40L22 20L42 32ZM74 40L78 20L58 32Z" class="f-white" />
    <ellipse cx="50" cy="60" rx="27" ry="27" class="f-white" />
    <path d="M50 4L42 38H58Z" class="f-amber" /><path d="M46.4 24H53.6M44.8 31H55.2" class="s-ink" stroke-width="1.6" opacity="0.3" />
    <path d="M36 40Q50 26 64 40Q57 49 50 43Q43 49 36 40Z" class="f-pink" />
    <ellipse cx="50" cy="72" rx="15" ry="10" class="f-blush" />
    <ellipse cx="45" cy="72" rx="2" ry="2.6" class="f-ink" /><ellipse cx="55" cy="72" rx="2" ry="2.6" class="f-ink" />
    <circle cx="38" cy="58" r="3.6" class="f-ink" /><circle cx="62" cy="58" r="3.6" class="f-ink" />
  {:else if p.id === 'dragon'}
    <path d="M30 42Q14 34 18 8Q34 16 40 34ZM70 42Q86 34 82 8Q66 16 60 34Z" class="f-cream" />
    <path d="M40 30L44 14L49 27L53 12L57 28L62 16L62 34Z" class="f-amber" />
    <ellipse cx="50" cy="58" rx="32" ry="28" class="f-lime" />
    <ellipse cx="50" cy="72" rx="20" ry="13" class="f-cream" />
    <circle cx="43" cy="69" r="2.2" class="f-ink" /><circle cx="57" cy="69" r="2.2" class="f-ink" />
    <path d="M42 78Q50 84 58 78" class="s-ink" stroke-width="2.2" stroke-linecap="round" fill="none" />
    <circle cx="35" cy="50" r="8" class="f-white" /><circle cx="65" cy="50" r="8" class="f-white" />
    <ellipse cx="35" cy="50" rx="2.4" ry="6.5" class="f-ink" /><ellipse cx="65" cy="50" rx="2.4" ry="6.5" class="f-ink" />
    <path d="M24 42L34 45M76 42L66 45" class="s-ink" stroke-width="3" stroke-linecap="round" />
  {:else if p.id === 'pirate'}
    <circle cx="50" cy="62" r="24" class="f-skin" />
    <path d="M26 52L72 64" class="s-ink" stroke-width="2.5" stroke-linecap="round" />
    <ellipse cx="38" cy="58" rx="8" ry="7" class="f-ink" /><circle cx="62" cy="60" r="3.6" class="f-ink" />
    <path d="M40 76Q50 84 60 76" class="s-ink" stroke-width="2.5" stroke-linecap="round" fill="none" />
    <path d="M10 48Q50 -6 90 48Q50 40 10 48Z" class="f-ink" />
    <circle cx="50" cy="30" r="7" class="f-white" /><circle cx="47.5" cy="29" r="1.8" class="f-ink" /><circle cx="52.5" cy="29" r="1.8" class="f-ink" />
  {:else if p.id === 'viking'}
    <path d="M22 42Q6 38 8 12Q20 18 30 32ZM78 42Q94 38 92 12Q80 18 70 32Z" class="f-cream" />
    <path d="M24 58Q22 90 50 94Q78 90 76 58Q50 78 24 58Z" class="f-orange" />
    <circle cx="50" cy="60" r="22" class="f-skin" />
    <path d="M23 52A27 27 0 0 1 77 52Z" class="f-steel" />
    <rect x="21" y="48" width="58" height="7" rx="3.5" class="f-grey" />
    <circle cx="40" cy="64" r="3" class="f-ink" /><circle cx="60" cy="64" r="3" class="f-ink" />
  {:else if p.id === 'knight'}
    <path d="M50 3Q38 8 45 24H55Q62 8 50 3Z" class="f-pink" />
    <path d="M24 78V46Q24 22 50 22Q76 22 76 46V78Q50 92 24 78Z" class="f-grey" />
    <path d="M50 22V43M50 55V88" class="s-steel" stroke-width="3" />
    <rect x="30" y="43" width="40" height="12" rx="6" class="f-ink" />
  {:else if p.id === 'chef'}
    <circle cx="35" cy="28" r="13" class="f-white" /><circle cx="65" cy="28" r="13" class="f-white" /><circle cx="50" cy="20" r="14" class="f-white" />
    <rect x="32" y="34" width="36" height="13" rx="3" class="f-grey" />
    <circle cx="50" cy="66" r="22" class="f-skin" />
    <circle cx="41" cy="62" r="3" class="f-ink" /><circle cx="59" cy="62" r="3" class="f-ink" />
    <circle cx="32" cy="68" r="3.5" class="f-blush" opacity="0.8" /><circle cx="68" cy="68" r="3.5" class="f-blush" opacity="0.8" />
    <path d="M32 73Q41 66 50 72Q59 66 68 73Q59 80 50 75Q41 80 32 73Z" class="f-ink" />
  {:else if p.id === 'octopus'}
    <path d="M20 58Q16 92 30 90Q38 88 34 76Q38 92 49 90Q58 88 52 76Q58 92 68 90Q82 90 80 58Z" class="f-violet" />
    <ellipse cx="50" cy="44" rx="31" ry="29" class="f-violet" />
    <circle cx="38" cy="46" r="7.5" class="f-white" /><circle cx="62" cy="46" r="7.5" class="f-white" />
    <circle cx="39" cy="47" r="3.4" class="f-ink" /><circle cx="61" cy="47" r="3.4" class="f-ink" />
    <circle cx="27" cy="58" r="3.6" class="f-pink" opacity="0.6" /><circle cx="73" cy="58" r="3.6" class="f-pink" opacity="0.6" />
    <path d="M43 62Q50 68 57 62" class="s-ink" stroke-width="2.5" stroke-linecap="round" fill="none" />
  {:else if p.id === 'bee'}
    <ellipse cx="27" cy="30" rx="11" ry="18" class="f-white" opacity="0.92" transform="rotate(-32 27 30)" /><ellipse cx="73" cy="30" rx="11" ry="18" class="f-white" opacity="0.92" transform="rotate(32 73 30)" />
    <path d="M42 30L35 14M58 30L65 14" class="s-ink" stroke-width="3" stroke-linecap="round" /><circle cx="34" cy="12" r="4" class="f-ink" /><circle cx="66" cy="12" r="4" class="f-ink" />
    <circle cx="50" cy="58" r="30" class="f-amber" />
    <path d="M24 44Q50 33 76 44" class="s-ink" stroke-width="7" stroke-linecap="round" fill="none" />
    <path d="M32 80Q50 90 68 80" class="s-ink" stroke-width="7" stroke-linecap="round" fill="none" />
    <circle cx="40" cy="58" r="4" class="f-ink" /><circle cx="60" cy="58" r="4" class="f-ink" />
    <circle cx="41.4" cy="56.6" r="1.3" class="f-white" /><circle cx="61.4" cy="56.6" r="1.3" class="f-white" />
    <path d="M44 68Q50 74 56 68" class="s-ink" stroke-width="2.5" stroke-linecap="round" fill="none" />
  {:else if p.id === 'dog'}
    <ellipse cx="23" cy="52" rx="10" ry="23" class="f-brown" transform="rotate(12 23 52)" /><ellipse cx="77" cy="52" rx="10" ry="23" class="f-brown" transform="rotate(-12 77 52)" />
    <circle cx="50" cy="54" r="28" class="f-cream" />
    <circle cx="62" cy="48" r="10.5" class="f-bear" />
    <circle cx="38" cy="48" r="3.6" class="f-ink" /><circle cx="62" cy="48" r="3.6" class="f-ink" />
    <ellipse cx="50" cy="67" rx="13" ry="10" class="f-white" />
    <path d="M44 72Q50 82 56 72Z" class="f-pink" />
    <ellipse cx="50" cy="61" rx="5.5" ry="4" class="f-ink" />
    <path d="M50 65V72" class="s-ink" stroke-width="2" stroke-linecap="round" />
  {/if}
</svg>

<style>
  .avatar { flex: none; display: block; }
  .tile { fill: var(--tone); }
  .f-amber { fill: var(--persona-amber); }
  .f-bear { fill: var(--persona-bear); }
  .f-bearin { fill: var(--persona-bearin); }
  .f-blush { fill: var(--persona-blush); }
  .f-brim { fill: var(--persona-brim); }
  .f-brown { fill: var(--persona-brown); }
  .f-cream { fill: var(--persona-cream); }
  .f-hat { fill: var(--persona-hat); }
  .f-ink { fill: var(--persona-ink); }
  .f-lime { fill: var(--persona-lime); }
  .f-muzzle { fill: var(--persona-muzzle); }
  .f-nose { fill: var(--persona-nose); }
  .f-orange { fill: var(--persona-orange); }
  .f-pink { fill: var(--persona-pink); }
  .f-skin { fill: var(--persona-skin); }
  .f-visor { fill: var(--persona-visor); }
  .f-white { fill: var(--persona-white); }
  .f-grey { fill: var(--persona-grey); }
  .f-steel { fill: var(--persona-steel); }
  .f-violet { fill: var(--persona-violet); }
  .s-ink { stroke: var(--persona-ink); }
  .s-pink { stroke: var(--persona-pink); }
  .s-steel { stroke: var(--persona-steel); }
</style>
