<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { expectedMs, isPhase, noteSendTime, phaseFill, sendFill } from '$lib/request/sendline'
  import { timingSegments } from '$lib/response/timingbar'

  // The line along the bottom edge of the address bar while a send runs (see lib/request/sendline: it fills by the clock toward
  // how long this request took last time and, when Go reports the stage the request has reached, keeps to that stage's
  // part of the bar and takes its colour). When the answer arrives it completes and fades; a send that is cancelled or fails fades where it was. It is only a picture of
  // progress: the Cancel button carries the time in words. Put it inside a positioned box.
  // When the send is over, the same place shows where its time went: the response's phases as coloured segments (the colours
  // of the bar's key in the response's popover), each with its name and time on hover. Before: the loader faded to nothing and
  // the response pane drew this bar again, with a key under it, in two rows of its own.
  // The line is 3 px and its colours are lifted (saturated and brighter) to match the highlight that sweeps along it.
  // A soft highlight sweeps along the line for as long as the send runs, so a wait with nothing to report still looks alive;
  // a notebook block draws the same line along its header (flat).
  let { node, sending, newest, answered = false, phases = [], stage = '', showResult = true, flat = false }: {
    node: string
    sending: boolean
    /** The id of the newest send (anything that is a new value for a new send): a send that ends with a new one has been answered. */
    newest: unknown
    /** The newest send got an answer (it was not cancelled and did not fail with no reply). */
    answered?: boolean
    /** The phases of the response on screen: what a request is expected to take before one has been timed here. */
    phases?: { name: string; startMs: number; ms: number }[]
    /** The stage the request in flight has reached (dns, connect, tls, waiting, receiving), as Go reports it; '' when it does not. */
    stage?: string
    /** Draw the response's timing bar once the send is over (the Advanced view); the loader plays either way. */
    showResult?: boolean
    /** Lie along a straight edge (a block's header) instead of the rounded bottom of the address bar. */
    flat?: boolean
  } = $props()

  let fill = $state(0)
  let startedAt = $state(0)
  let phase = $state<'idle' | 'run' | 'ok' | 'gone'>('idle')

  // Go sends a whole new view on every event, so `sending` is read through a derived (an effect that read the prop
  // itself would start again each time, with the line back at nothing). The end of a send is told in the effect's body,
  // not in a cleanup: what a cleanup reads of the props is from before the update that ended the send.
  const running = $derived(sending)
  const segments = $derived(timingSegments(phases))
  // Read when the line ticks, so the stage in force then is the one used (a prop read in a callback is its current value).
  const fillNow = (ms: number) => (isPhase(stage) ? phaseFill(stage, ms, expect) : sendFill(ms, expect))
  let was = false
  let from = 0
  let before: unknown
  let expect: number | undefined
  let ticker: ReturnType<typeof setInterval> | undefined
  $effect(() => {
    const now = running
    if (now === was) return
    was = now
    if (now) {
      from = Date.now()
      before = untrack(() => newest)
      expect = untrack(() => expectedMs(node, phases))
      startedAt = from
      fill = 0
      phase = 'run'
      ticker = setInterval(() => (fill = fillNow(Date.now() - from)), 80)
      return
    }
    clearInterval(ticker)
    const got = untrack(() => newest) !== before && untrack(() => answered)
    if (got) noteSendTime(node, Date.now() - from)
    phase = got ? 'ok' : 'gone'
  })
  onMount(() => () => clearInterval(ticker))
</script>

{#key startedAt}
  <span class="track" class:flat aria-hidden="true"><span class="line {phase}" style:--fill={`${fill * 100}%`}></span></span>
{/key}
{#if showResult && !running && segments.length}
  <span class="result" role="img" aria-label="Where the time went: {segments.map((t) => t.label).join(', ')}">
    <span class="rbar">{#each segments as t (t.name)}<span class="seg {t.kind}" style:width="{t.pct}%" title={t.label}></span>{/each}</span>
  </span>
{/if}

<style>
  /* Both bars run along the bottom of the address bar, over its border, and the bar's own rounded corners cut them: they start
     and end where the edge curves up, not at a distance from the corners that nothing on the screen marks. The rim is
     that cut: a box as tall as the corner radius, clipped to the bar's outline, with the bar inside it at the bottom. */
  .track, .result { position: absolute; left: -1px; right: -1px; bottom: -1px; height: var(--r-lg); overflow: hidden; border-radius: 0 0 var(--r-lg) var(--r-lg); pointer-events: none; }
  /* The line is a rainbow: the spectrum is painted across the whole track and the fill uncovers it (clip-path), so the
     colour at a point never changes as the line grows, and the spectrum slides along while the send runs. The stops
     are the status tokens, so each theme gets a set that reads on its own background. The first stop is repeated at
     the end, and the gradient holds the spectrum twice in a box twice as wide as the track, so the slide by one track
     width loops without a seam and the whole spectrum is always in view. */
  .line {
    --spectrum: var(--st-pink), var(--st-amber), var(--st-green), var(--st-teal), var(--st-sky), var(--st-blue), var(--st-purple), var(--st-pink);
    position: absolute; left: 0; bottom: 0; display: block; height: 3px; width: 100%; opacity: 0;
    background: linear-gradient(90deg, var(--spectrum), var(--spectrum)); background-size: 200% 100%;
    clip-path: inset(0 100% 0 0 round var(--r-pill));
  }
  .track.flat { height: 3px; border-radius: 0; }
  .line.run {
    /* The spectrum is lifted to the shimmer's brightness: the status colours alone read muted beside the highlight. */
    filter: saturate(1.5) brightness(1.2);
    opacity: 1; clip-path: inset(0 calc(100% - var(--fill)) 0 0 round var(--r-pill));
    transition: clip-path var(--t-fast) linear;
    animation: spectrum 1.6s linear infinite;
  }
  @keyframes spectrum { to { background-position-x: 100%; } }
  /* A soft highlight sweeps along the filled part for as long as the send runs, so a wait with nothing to report (the server
     is thinking, a message has not come yet) still looks alive: the line is held short of the end, and the sheen keeps moving. */
  .line.run::after {
    content: ''; position: absolute; inset: 0;
    background: linear-gradient(90deg, transparent 35%, color-mix(in srgb, white 75%, transparent) 50%, transparent 65%); background-size: 250% 100%;
    animation: sheen 1.6s ease-in-out infinite;
  }
  @keyframes sheen { from { background-position-x: 100%; } to { background-position-x: -100%; } }
  /* The result: the same track, a little taller so the thin segments can be told apart, and tall to the pointer so each
     can be hovered. It fades in as the loader fades out. */
  .result { display: flex; align-items: flex-end; animation: resultin var(--t-base) var(--ease-out) var(--t-fast) backwards; }
  /* The bar is 3 px tall and its segments are 9 px, so each can be hovered: the top of a segment is padding, which is not painted. */
  .rbar { display: flex; gap: 1px; width: 100%; height: 9px; pointer-events: auto; }
  .seg { min-width: 2px; padding-top: var(--sp-1-5); background-clip: content-box; }
  .seg.setup { background-color: var(--data); }
  .seg.wait { background-color: var(--info); }
  .seg.download { background-color: var(--ok); }
  @keyframes resultin { from { opacity: 0; } }
  /* The answer is in: the line runs to the end and fades. */
  .line.ok { clip-path: inset(0 0 0 0 round var(--r-pill)); opacity: 0; transition: clip-path var(--t-fast) var(--ease-out), opacity var(--t-base) var(--ease-out) var(--t-fast); }
  .line.gone { clip-path: inset(0 calc(100% - var(--fill)) 0 0 round var(--r-pill)); opacity: 0; transition: opacity var(--t-base) var(--ease-out); }
  /* No movement: a steady, dimmer line for as long as the send runs (as the busy bar does); the spectrum stays. */
  @media (prefers-reduced-motion: reduce) { .line.run { clip-path: inset(0 0 0 0 round var(--r-pill)); opacity: 0.6; } .line.run::after { animation: none; display: none; } }
  :global([data-animations='off']) .line.run { clip-path: inset(0 0 0 0 round var(--r-pill)); opacity: 0.6; }
  :global([data-animations='off']) .line.run::after { animation: none; display: none; }
</style>
