<script lang="ts">
  // A figure with its unit ("142ms", "1.24 s") that counts up to its value when `on`: the time of a send that has just
  // answered. Text it cannot read is shown as it is, and so is every figure with animations off.
  import { countAt } from '$lib/format/countat'
  import { tokenEase, tokenMs, tween } from '$lib/ui/motion'

  let { text, on = false }: { text: string; on?: boolean } = $props()
  let at = $state(1)
  $effect(() => {
    void text
    if (!on) return
    const stop = tween(tokenMs('--t-slow'), tokenEase('--ease-out'), (e) => (at = e))
    return () => {
      stop()
      at = 1
    }
  })
</script>

{countAt(text, at)}
