<script lang="ts">
  import CopyButton from '../ui/CopyButton.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Popover from '../ui/Popover.svelte'
  import Status from '../display/Status.svelte'
  import VariableLink from '../env/VariableLink.svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { ADDRESS_BUTTON_LABEL, addressButtonShown, addressMark, addressMarkNote, isGuarded, pieceLabel, pieceStyle, pieceText, type SendsTo } from '$lib/request/sendsto'
  import type { RequestView } from '$lib/app/types'

  // The resolved address, on demand: a small button at the end of the address bar, only when the URL has a {{variable}}
  // or cannot be worked out. It opens a popover under the bar with the address with every variable filled in for the
  // selected environment, each part tinted by where it comes from (environment, secret, generator, nothing). A secret is
  // only ever dots. The popover follows the environment while it is open, so the host of production is seen to be
  // another host. A variable opens its card. Go renders it with the engine that sends (RequestService.SendsTo); nothing
  // is resolved here. A dot on the button keeps what matters in view: a value is missing or the address fails, or the
  // environment asks before a write.
  // Before: a permanent "Sends to" row sat under the address bar and mostly repeated the URL.
  let { view }: { view: RequestView } = $props()
  let sends = $state<SendsTo | null>(null)
  let bump = $state(0)
  // The environment changed since the address before: its parts fade in, so the change is seen. Not for an edit.
  let changed = $state(false)
  let lastEnv: string | undefined
  // Where the popover opens: under the address field, from its left edge, and as wide as it (within reason).
  let at = $state<{ x: number; y: number; width: number } | null>(null)

  // What the address is made from; the effect does not run for an edit of the request that cannot change it.
  const key = $derived(JSON.stringify([view.current.URL, view.current.Query, view.current.Variables]))

  $effect(() => {
    void key
    void app.tree
    void bump
    let stale = false
    RequestService.SendsTo(view.node).then((s) => {
      if (stale) return
      const got = s
      changed = lastEnv !== undefined && lastEnv !== got.environment
      lastEnv = got.environment
      sends = got
    })
    return () => (stale = true)
  })

  const protectedEnvs = $derived(app.tree?.protected ?? [])
  const shown = $derived(view.kind === 'http' && addressButtonShown(sends))
  const mark = $derived(addressMark(sends, protectedEnvs))
  const note = $derived(addressMarkNote(sends, mark))
  const guarded = $derived(isGuarded(sends, protectedEnvs))

  function open(e: MouseEvent) {
    const bar = (e.currentTarget as HTMLElement).closest('.addr')
    const r = (bar?.querySelector('.url') ?? (e.currentTarget as HTMLElement)).getBoundingClientRect()
    at = { x: r.left, y: (bar ?? (e.currentTarget as HTMLElement)).getBoundingClientRect().bottom, width: Math.min(Math.max(r.width, 360), 600) }
  }
</script>

{#if shown && sends}
  <span class="rb">
    <IconButton icon="eye" size="md" label={note ? `${ADDRESS_BUTTON_LABEL}. ${note}` : ADDRESS_BUTTON_LABEL} hint={note ? `${ADDRESS_BUTTON_LABEL}. ${note}` : ADDRESS_BUTTON_LABEL} aria-haspopup="dialog" aria-expanded={at !== null} onclick={open} />
    {#if mark}<span class="dot {mark}" aria-hidden="true"></span>{/if}
  </span>
  {#if at}
    <Popover x={at.x} y={at.y} width={at.width} height={150} label="Address with variables filled in" onclose={() => (at = null)}>
      <div class="head">
        <span class="lab">Sends to</span>
        {#if sends.environment}<span class="env" title="The selected environment">{sends.environment}</span>{/if}
        {#if guarded}<span title="{sends.environment} asks before a request that changes data is sent"><Status tone="warn">asks before writes</Status></span>{/if}
      </div>
      {#if sends.error}
        <p class="val muted">The address cannot be worked out: {sends.error}</p>
      {:else}
        {#key sends.environment}
          <p class="val" class:swap={changed}>{#each sends.pieces as p, i (i)}{#if p.expr}<VariableLink expr={p.expr} node={view.node} label={pieceLabel(p, sends.environment)} style={pieceStyle(p.source)} onchanged={() => bump++}>{pieceText(p)}</VariableLink>{:else}<span>{p.text}</span>{/if}{/each}</p>
        {/key}
        <div class="foot"><CopyButton small variant="ghost" title="Copy the address as shown (a secret stays hidden)" text={sends.text} what="the address" /></div>
      {/if}
    </Popover>
  {/if}
{/if}

<style>
  .rb { position: relative; flex: none; display: inline-flex; margin-right: var(--sp-1-5); }
  /* The mark: a dot on the corner of the icon, ringed in the bar's colour so it reads over it. Its words are in the icon's name. */
  .dot { position: absolute; top: 2px; right: 2px; width: 7px; height: 7px; border-radius: 50%; box-shadow: 0 0 0 1.5px var(--panel); pointer-events: none; }
  .dot.warn { background: var(--warn); }
  .dot.missing { background: var(--fail); }
  .head { display: flex; align-items: center; gap: var(--sp-2); }
  .lab { flex: none; font: var(--fw-strong) var(--fs-xs) var(--font, system-ui); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  .env { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font: var(--fw-strong) var(--fs-xs) var(--font, system-ui); color: var(--text); }
  .val { margin: 0; font: var(--fs-sm) var(--mono, ui-monospace, monospace); color: var(--text); overflow-wrap: anywhere; line-height: 1.6; }
  .val.muted { color: var(--muted); font-family: var(--font, system-ui); }
  /* The chips' own 1px edge is transparent: pulled in, so the parts of the address meet as they do in the URL. */
  .val :global(.vl) { margin: 0 -1px; }
  .foot { display: flex; justify-content: flex-end; }
  .swap { animation: sendsto-swap calc(var(--t-wash) / 3) var(--ease-out); }
  @keyframes sendsto-swap { from { opacity: 0.1; transform: translateY(3px); } }
</style>
