<script lang="ts">
  // The mark of something going on, as the Activity list and chip draw it: a ring that turns for what is working
  // (`spin`), a dot that blinks for what is held open (`ok` for a connection, `info` for a stream). Both stand still under
  // reduced motion. One copy of the keyframes, so the chip and the rows cannot drift apart.
  let { kind }: { kind: 'spin' | 'ok' | 'info' } = $props()
</script>

<span class="mark {kind}" aria-hidden="true"></span>

<style>
  .mark { flex: none; display: inline-block; }
  .spin { width: 14px; height: 14px; border: 2px solid var(--info); border-right-color: transparent; border-radius: 50%; animation: markspin 0.7s linear infinite; }
  .ok, .info { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); animation: markblink 1.2s var(--ease-inout) infinite; }
  .info { background: var(--info); }
  @keyframes markspin { to { transform: rotate(360deg); } }
  @keyframes markblink { 50% { opacity: 0.35; } }
  @media (prefers-reduced-motion: reduce) { .mark { animation: none; } }
  :global([data-animations='off']) .mark { animation: none; }
</style>
