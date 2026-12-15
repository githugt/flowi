<script lang="ts">
  import { verbKey } from '$lib/ui/verbs'
  // A verb (GET, MQTT …) in its colour. "pill" has the tinted, glowing outline of the tree and the pickers;
  // "text" is the bare coloured text (the tabs). `compact` is the pill for a row of a list or tree: smaller, no glow.
  let { verb, text: shown, pill = true, short = false, compact = false }: { verb: string; text?: string; pill?: boolean; short?: boolean; compact?: boolean } = $props()
  const key = $derived(verbKey(verb))
  // httpie-style short forms keep the tab narrow.
  const text = $derived(shown ?? (short ? (verb === 'DELETE' ? 'DEL' : verb.slice(0, 5)) : verb))
</script>

<span class="verb" class:pill class:compact style:--v={`var(--v-${key})`}>{text}</span>

<style>
  .verb { color: var(--v); font-weight: var(--fw-bold); font-size: var(--fs-xs); letter-spacing: var(--ls-wide); white-space: nowrap; }
  .pill {
    display: inline-block;
    min-width: 3.2em;
    box-sizing: border-box;
    text-align: center;
    padding: 1px var(--sp-1-5);
    border-radius: var(--r-md);
    background: color-mix(in srgb, var(--v) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--v) 50%, transparent);
    box-shadow: 0 0 6px color-mix(in srgb, var(--v) 30%, transparent);
  }
  /* The chip of a list or tree row, as the mockup draws it: a tint and no outline, small type, tight padding (a row's 30px holds a chip of about 16). */
  .pill.compact { min-width: 0; font-family: var(--mono); font-weight: var(--fw-strong); font-size: calc(var(--fs-xs) - 1.5px); line-height: 1; padding: var(--sp-0-5) var(--sp-1); border-color: transparent; border-radius: var(--r-sm); box-shadow: none; }
</style>
