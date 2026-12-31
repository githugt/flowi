<script lang="ts">
  // Simple | Advanced, with both words on it, as a sliding pill (a mode of the whole window). It lives in the status bar, so it is sized to
  // sit in a row of the bar's height without making it taller; the tab bar keeps its room for tabs. Simple is the calmer window; Advanced is every
  // control and detail. The choice is the appearance.view setting, so it is kept.
  import Segmented from './Segmented.svelte'
  import { app } from '$lib/app/app.svelte'

  const items = [
    { id: 'simple', label: 'Simple', title: 'What you need to send a request and read the answer' },
    { id: 'advanced', label: 'Advanced', title: 'Every control and every detail' },
  ]
</script>

<span class="view" role="presentation" onpointerdown={(e) => e.stopPropagation()}>
  <Segmented pill inset label="View" {items} value={app.advanced ? 'advanced' : 'simple'} onpick={(v) => app.setView(v === 'advanced' ? 'advanced' : 'simple')} />
</span>

<style>
  /* The pill is the bar's row less a hair at top and bottom: the row's height is the control height, and the bar does not grow for it. */
  .view { display: inline-flex; flex: none; --pill-inset: 1px; --pill-gap: 2px; --pill-h: max(24px, calc(var(--ctl-h) - 8px)); --pill-px: var(--sp-2-5); font-size: var(--fs-sm); }
</style>
