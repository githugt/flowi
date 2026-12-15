<script lang="ts">
  // The Schema Registry part of a Kafka request's Binding tab: the value format (none, Avro, Protobuf, JSON Schema) and the
  // fields that apply to it. Which fields apply, and where an empty registry address comes from, are Go's
  // (vm.KafkaSchemaForm); this form shows them and reports each edit as a binding name and value. The registry password is a
  // credential: it shows as dots and is written as {{secret.name}}.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { KafkaSchemaForm } from '../../../bindings/github.com/githugt/flowi/app/internal/vm'
  import { errorText } from '$lib/app/errors'
  import { sensitiveName } from '$lib/settings/sensitive'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'

  let { format, valueOf, onset }: { format: string; valueOf: (key: string) => string; onset: (key: string, value: string) => void } = $props()

  let form = $state<KafkaSchemaForm | null>(null)
  let problem = $state('')
  // Asked again when the format changes: the fields follow it.
  $effect(() => {
    const f = format
    let stale = false
    RequestService.KafkaSchemaForm(f).then(
      (v) => { if (!stale) form = v },
      (e) => { if (!stale) problem = errorText(e) },
    )
    return () => { stale = true }
  })
</script>

<div class="kafka" role="group" aria-label="Schema Registry">
  {#if problem}<p class="err" role="alert">{problem}</p>{/if}
  <Field label="Message value format">
    <Select value={format} onchange={(e) => onset('value.format', e.currentTarget.value === 'none' ? '' : e.currentTarget.value)}>
      {#each form?.formats ?? [] as f (f.id)}<option value={f.id}>{f.label}</option>{/each}
    </Select>
  </Field>
  {#if form?.fields.length}
    <p class="muted-note">Write the message as JSON: Flowi encodes it with the schema from the registry, and shows the messages it reads as JSON.</p>
    {#each form.fields as f (f.key)}
      <Field label={f.label}>
        <TextInput mono secret={f.secret || sensitiveName(f.key)} placeholder={f.placeholder} value={valueOf(f.key)} ontext={(t) => onset(f.key, t)} />
      </Field>
      {#if f.help}<p class="muted-note help">{f.help}</p>{/if}
    {/each}
    <p class="muted-note">{form.registryNote}</p>
  {/if}
</div>

<style>
  .kafka { display: flex; flex-direction: column; gap: var(--sp-2); margin-bottom: var(--sp-3); }
  .help { margin: calc(-1 * var(--sp-1)) 0 0; }
  .err { color: var(--fail-text); font-size: var(--fs-sm); margin: 0; }
</style>
