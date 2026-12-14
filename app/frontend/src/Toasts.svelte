<script lang="ts">
  import IconButton from './IconButton.svelte'
  import { ui } from './lib/ui.svelte'
  import Button from './Button.svelte'
  import { splitCodes } from './lib/errorcode'
  import { row } from './lib/motion'

  // A stripe of the status colour on the left, and a glyph for the shape: an error does not rest on red alone.
  const glyph = (level: string): string => (level === 'error' ? '✕' : level === 'warn' ? '!' : '✓')
  // The line along the foot of a toast drains over the time it stays, so a person can see how long they have. A toast held by the
  // pointer or focus holds its line (CSS) and, when let go, the line starts again over the time it then stays (ui.resume).
  let letgo = $state<Record<number, number>>({})
  const left = (id: number, life: number | undefined): number => (letgo[id] ? Math.min(life ?? 4000, 4000) : (life ?? 4000))
  const release = (id: number) => {
    letgo[id] = (letgo[id] ?? 0) + 1
    ui.resume(id)
  }
</script>

<p class="sr-only" role="status" aria-live="polite">{ui.said}</p>
<div class="toasts" aria-live="polite">
  {#each ui.toasts as t (t.id)}
    {@const parts = splitCodes(t.text)}
    <!-- It rises in (CSS, below) and leaves to the right while the others close the gap; a toast that goes because the stack is full leaves the same way. -->
    <div class="toast {t.level}" out:row={{ gap: 8, slide: 16 }} role={t.level === 'error' ? 'alert' : undefined} onpointerenter={() => ui.pause(t.id)} onpointerleave={() => release(t.id)} onfocusin={() => ui.pause(t.id)} onfocusout={() => release(t.id)}>
      <span class="glyph" aria-hidden="true">{glyph(t.level)}</span><span class="text">{parts.body}{#if (t.count ?? 1) > 1} <span class="count" title="The same message came {t.count} times">×{t.count}</span>{/if}{#if parts.codes.length}<small class="code" title="Quote this when you report a problem">{parts.codes.join(', ')}</small>{/if}</span>
      {#if t.action}<Button small onclick={() => (ui.dismissToast(t.id), t.action?.run())}>{t.action.label}</Button>{/if}
      <IconButton icon="close" size={12} label="Dismiss" onclick={() => ui.dismissToast(t.id)} />
      {#key `${t.count ?? 1}:${letgo[t.id] ?? 0}`}<i class="drain" aria-hidden="true" style:--life="{left(t.id, t.life)}ms"></i>{/key}
    </div>
  {/each}
</div>

<style>
  @keyframes rise { from { opacity: 0; transform: translateY(8px) scale(.98); } }
  .toasts { position: fixed; right: 16px; bottom: 16px; display: flex; flex-direction: column; gap: 8px; z-index: var(--z-top); }
  @keyframes drain { to { transform: scaleX(0); } }
  .toast { position: relative; overflow: hidden; display: flex; align-items: baseline; gap: 8px; max-width: 380px; padding: 9px 14px 9px 12px; border-radius: var(--r-lg); background: var(--raised); border: 1px solid var(--line); border-left: 3px solid var(--accent); box-shadow: var(--shadow); animation: rise var(--t-slow) var(--ease-out); }
  .toast.error { border-left-color: var(--fail); --line-tone: var(--fail); }
  .toast.warn { border-left-color: var(--warn); --line-tone: var(--warn); }
  /* The line of the time left: it shrinks to the left over the toast's life, in the toast's own colour, and waits while the toast is held. */
  .drain { position: absolute; left: 0; right: 0; bottom: 0; height: 2px; background: var(--line-tone, var(--accent)); transform-origin: left; animation: drain var(--life, 4000ms) linear forwards; pointer-events: none; }
  .toast:hover .drain, .toast:focus-within .drain { animation-play-state: paused; }
  .text { flex: 1; min-width: 0; overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .code { display: block; margin-top: 2px; color: var(--muted); font-size: var(--fs-xs); font-family: var(--mono); }
  .count { color: var(--muted); font-size: var(--fs-xs); white-space: nowrap; }
  .glyph { flex: none; width: 1em; text-align: center; font-weight: 700; color: var(--accent); }
  .error .glyph { color: var(--fail-text); }
  .warn .glyph { color: var(--warn); }
  @media (prefers-reduced-motion: reduce) { .toast { animation: none; } }
</style>
