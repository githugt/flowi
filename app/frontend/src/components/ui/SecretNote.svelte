<script lang="ts">
  import Button from './Button.svelte'
  import { SecretsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { SecretFieldView } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { askSecret } from '$lib/secrets/ask.svelte'
  import { stateWords } from '$lib/secrets/plan'

  // The line under a field that can hold a credential: whether what is in it is saved as plain text or read from a
  // secret, which environments hold that secret, and the way into the picker.
  // Before: a typed token and a secret looked alike, and nothing said which environment a secret's value was for.
  let {
    value,
    field,
    named = false,
    context = '',
    use,
    plainIn,
    onchange,
  }: {
    value: string
    /** The header, parameter or option, for the name to suggest. */
    field: string
    /** The field is a header or parameter, which holds a credential only if its name says so. */
    named?: boolean
    context?: string
    use?: string
    /** Where plain text is saved: "the request's file". */
    plainIn: string
    onchange: (value: string) => void
  } = $props()

  let view = $state<SecretFieldView | null>(null)
  let reads = 0
  async function read(n: string, v: string) {
    const mine = ++reads
    const got = await SecretsService.Field(n, v).catch(() => null)
    if (mine === reads) view = got
  }
  const holder = $derived(named ? field : '')
  $effect(() => void read(holder, value))

  const current = $derived(app.tree?.selected ?? '')
  // The environment in use is said first.
  const places = $derived([...(view?.places ?? [])].sort((a, b) => Number(b.environment === current) - Number(a.environment === current)))

  async function open() {
    const v = view
    if (!v) return
    const secret = v.kind === 'secret'
    // A field that holds more than the secret ("https://…/{{secret.x}}") keeps the rest, and is not offered as plain.
    const ref = new RegExp(`\\{\\{\\s*secret\\.${v.name}\\s*\\}\\}`)
    const whole = !secret || value.slice(v.prefix.length).replace(ref, '') === ''
    const name = secret ? v.name : await SecretsService.Suggest(context, field)
    const choice = await askSecret({ use, prefix: secret && !whole ? '' : v.prefix, name, value: secret ? '' : v.literal, plainIn: whole ? plainIn : undefined })
    if (!choice) return
    if (choice.kind === 'plain') onchange(v.prefix + choice.value)
    else onchange(secret && !whole ? value.replace(ref, choice.reference) : choice.reference)
    void read(holder, value) // the values stored may have changed while the text did not
  }
</script>

{#if view?.kind === 'plain'}
  <span class="secretnote plain">
    <span>Plain text: saved in {plainIn} as typed.</span>
    <Button type="button" variant="link" onclick={open}>Keep as a secret…</Button>
  </span>
{:else if view?.kind === 'secret'}
  <span class="secretnote">
    <span>Secret <code>{view.name}</code>:</span>
    {#each places as p (p.environment)}
      <span class="place" class:has={p.state === 'stored' || p.state === 'overridden' || p.state === 'provider'} class:cur={p.environment === current} title="{p.environment}: {stateWords(p.state)}">
        {p.state === 'stored' || p.state === 'overridden' || p.state === 'provider' ? '✓' : '✗'} {p.environment}
      </span>
    {:else}
      <span>no environment yet</span>
    {/each}
    <Button type="button" variant="link" onclick={open}>Change…</Button>
  </span>
{/if}

<style>
  .secretnote { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-0-5) var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .plain > span { color: var(--warn-text, var(--warn)); }
  code { font: var(--fs-sm) var(--mono); color: var(--text); }
  .place.has { color: var(--ok-text); }
  .place:not(.has) { color: var(--fail-text); }
  .place.cur { font-weight: var(--fw-strong); }
</style>
