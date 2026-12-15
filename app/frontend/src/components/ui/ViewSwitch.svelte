<script lang="ts">
  // Simple | Advanced, with both words on it, as a sliding pill (a mode of the whole window, so it is the one filled shape in the bar). Simple is the calmer window; Advanced is every
  // control and detail. The choice is the appearance.view setting, so it is kept.
  import Segmented from './Segmented.svelte'
  import { app } from '$lib/app/app.svelte'

  const items = [
    { id: 'simple', label: 'Simple', title: 'What you need to send a request and read the answer' },
    { id: 'advanced', label: 'Advanced', title: 'Every control and every detail' },
  ]
</script>

<span class="view" role="presentation" onpointerdown={(e) => e.stopPropagation()}>
  <Segmented pill label="View" {items} value={app.advanced ? 'advanced' : 'simple'} onpick={(v) => app.setView(v === 'advanced' ? 'advanced' : 'simple')} />
</span>

<style>
  .view { display: inline-flex; flex: none; }
</style>
