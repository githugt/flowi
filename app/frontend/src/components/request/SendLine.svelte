<script lang="ts">
  import { onMount, untrack } from 'svelte'
  import { expectedMs, isPhase, noteSendTime, phaseFill, sendFill } from '$lib/request/sendline'

  // The line along the bottom edge of the address bar while a send runs (see lib/request/sendline: it fills by the clock toward
  // how long this request took last time and, when Go reports the stage the request has reached, keeps to that stage's
  // part of the bar and takes its colour). When the answer arrives it completes and fades; a send that is cancelled or fails fades where it was. It is only a picture of
  // progress: the Cancel button carries the time in words. Put it inside a positioned box.
  let { node, sending, newest, answered = false, phases = [], stage = '' }: {
    node: string
    sending: boolean
    /** The id of the newest send of the request: a send that ends with a new one has been answered. */
    newest: number | undefined
    /** The newest send got an answer (it was not cancelled and did not fail with no reply). */
    answered?: boolean
    /** The phases of the response on screen: what a request is expected to take before one has been timed here. */
    phases?: { startMs: number; ms: number }[]
    /** The stage the request in flight has reached (dns, connect, tls, waiting, receiving), as Go reports it; '' when it does not. */
    stage?: string
  } = $props()

  let fill = $state(0)
  let startedAt = $state(0)
  let phase = $state<'idle' | 'run' | 'ok' | 'gone'>('idle')

  // Go sends a whole new view on every event, so `sending` is read through a derived (an effect that read the prop
  // itself would start again each time, with the line back at nothing). The end of a send is told in the effect's body,
  // not in a cleanup: what a cleanup reads of the props is from before the update that ended the send.
  const running = $derived(sending)
  // Read when the line ticks, so the stage in force then is the one used (a prop read in a callback is its current value).
  const fillNow = (ms: number) => (isPhase(stage) ? phaseFill(stage, ms, expect) : sendFill(ms, expect))
  let was = false
  let from = 0
  let before: number | undefined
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
  <span class="track" aria-hidden="true"><span class="line {phase}" style:--fill={`${fill * 100}%`}></span></span>
{/key}

<style>
  .track { position: absolute; left: var(--r-lg); right: var(--r-lg); bottom: -1px; height: 2px; pointer-events: none; }
  /* The line is a rainbow: the spectrum is painted across the whole track and the fill uncovers it (clip-path), so the
     colour at a point never changes as the line grows, and the spectrum slides along while the send runs. The stops
     are the status tokens, so each theme gets a set that reads on its own background. The first stop is repeated at
     the end, and the gradient holds the spectrum twice in a box twice as wide as the track, so the slide by one track
     width loops without a seam and the whole spectrum is always in view. */
  .line {
    --spectrum: var(--st-pink), var(--st-amber), var(--st-green), var(--st-teal), var(--st-sky), var(--st-blue), var(--st-purple), var(--st-pink);
    display: block; height: 100%; width: 100%; border-radius: var(--r-pill); opacity: 0;
    background: linear-gradient(90deg, var(--spectrum), var(--spectrum)); background-size: 200% 100%;
    clip-path: inset(0 100% 0 0 round var(--r-pill));
  }
  .line.run {
    opacity: 1; clip-path: inset(0 calc(100% - var(--fill)) 0 0 round var(--r-pill));
    transition: clip-path var(--t-fast) linear;
    animation: spectrum 1.6s linear infinite;
  }
  @keyframes spectrum { to { background-position-x: 100%; } }
  /* The answer is in: the line runs to the end and fades. */
  .line.ok { clip-path: inset(0 0 0 0 round var(--r-pill)); opacity: 0; transition: clip-path var(--t-fast) var(--ease-out), opacity var(--t-base) var(--ease-out) var(--t-fast); }
  .line.gone { clip-path: inset(0 calc(100% - var(--fill)) 0 0 round var(--r-pill)); opacity: 0; transition: opacity var(--t-base) var(--ease-out); }
  /* No movement: a steady, dimmer line for as long as the send runs (as the busy bar does); the spectrum stays. */
  @media (prefers-reduced-motion: reduce) { .line.run { clip-path: inset(0 0 0 0 round var(--r-pill)); opacity: 0.6; } }
</style>
