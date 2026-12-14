<script lang="ts">
  // The minimap: the flow's extent, and the part of it the canvas shows. A click or drag on it moves the view there.
  import { minimapView, minimapWorthIt } from '$lib/canvas/minimap'
  import type { Viewport } from '$lib/canvas/canvasgestures.svelte'
  import type { Unit } from '$lib/app/types'

  let { units, vp, inspecting }: { units: Unit[]; vp: Viewport; inspecting: boolean } = $props()

  const bounds = $derived.by(() => {
    const minX = Math.min(...units.map((u) => u.x))
    const minY = Math.min(...units.map((u) => u.y))
    return { x: minX, y: minY, w: Math.max(...units.map((u) => u.x + u.w)) - minX, h: Math.max(...units.map((u) => u.y + u.h)) - minY }
  })
  const shown = $derived({ x: -vp.view.x / vp.view.k, y: -vp.view.y / vp.view.k, w: vp.size.w / vp.view.k, h: vp.size.h / vp.view.k })
  const mini = $derived(minimapView(shown, bounds))
  // The minimap only earns its place when part of the flow is out of view.
  const clipped = $derived(bounds.x < shown.x || bounds.y < shown.y || bounds.x + bounds.w > shown.x + shown.w || bounds.y + bounds.h > shown.y + shown.h)

  function pan(e: PointerEvent) {
    const m = e.currentTarget as SVGSVGElement
    const move = (ev: PointerEvent) => {
      const r = m.getBoundingClientRect()
      const vb = m.viewBox.baseVal
      vp.centreOn(vb.x + ((ev.clientX - r.left) / r.width) * vb.width, vb.y + ((ev.clientY - r.top) / r.height) * vb.height)
    }
    move(e)
    m.setPointerCapture(e.pointerId)
    m.onpointermove = move
    m.onpointerup = () => (m.onpointermove = m.onpointerup = null)
    e.stopPropagation()
  }
</script>

{#if minimapWorthIt(clipped, units.length, inspecting)}
  <svg class="minimap" viewBox={`${bounds.x - 40} ${bounds.y - 40} ${bounds.w + 80} ${bounds.h + 80}`} role="presentation" onpointerdown={pan}>
    {#each units as u (u.id)}<rect x={u.x} y={u.y} width={u.w} height={u.h} class={u.kind} />{/each}
    <rect class="view" x={mini.x} y={mini.y} width={mini.w} height={mini.h} />
  </svg>
{/if}

<style>
  .minimap {
    position: absolute;
    left: 16px;
    bottom: 16px;
    width: 150px;
    height: 90px;
    background: var(--panel);
    border: 1px solid var(--line);
    border-radius: var(--r-lg);
    box-shadow: var(--shadow);
    cursor: pointer;
  }
  .minimap rect { fill: var(--muted); opacity: 0.55; rx: 6; }
  .minimap rect.view { fill: color-mix(in srgb, var(--accent) 18%, transparent); stroke: var(--accent); stroke-width: 2px; vector-effect: non-scaling-stroke; opacity: 1; rx: 0; }
</style>
