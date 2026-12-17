<script lang="ts">
  // A test host for the Activity list: the window makes the hub once (App.svelte) and the footer's panel reads it.
  import ActivityList from '../../components/shell/ActivityList.svelte'
  import { createActivityHub } from '$lib/run/activityhub.svelte'
  import type { ActivityItem } from '$lib/run/activity'
  import { app } from '$lib/app/app.svelte'

  let { items }: { items: ActivityItem[] } = $props()
  const hub = createActivityHub(() => items)
</script>

<ActivityList {hub} onscreen={(id, title) => app.openScreen(id, title)} />
