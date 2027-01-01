<script lang="ts">
  // The calls the recorder leaves out, as chips: the two built-in rules can be switched off, the ones added here can be
  // taken away, and "+ add" opens the panel that builds a rule from one sentence. A rule looks at one thing only (the
  // method, the path, the status or the kind of answer), so `OPTIONS` never hides /order/options.
  import Button from '../ui/Button.svelte'
  import Popover from '../ui/Popover.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RecRule } from '$lib/app/types'
  import { draftToRule, emptyDraft, picksType, previewLine, ruleKinds, typeClasses, valueHint, withKind, withOp, type RuleKind, type RuleOp } from '$lib/run/recorder'
  import { errorText } from '$lib/app/errors'

  let { rules }: { rules: RecRule[] } = $props()

  const about: Record<string, string> = {
    preflight: 'The OPTIONS calls a browser sends first, before a call from another site. They carry Access-Control-Request-Method; a request of yours that happens to be called /order/options does not.',
    static: 'Calls whose answer is an image, a style sheet, a script or a font.',
  }

  let panel = $state<{ x: number; y: number } | null>(null)
  let draft = $state(emptyDraft())
  let preview = $state<{ matching: number; total: number; error?: string }>({ matching: 0, total: 0 })
  let error = $state('')
  const kind = $derived(ruleKinds.find((k) => k.kind === draft.kind)!)
  const rule = $derived(draftToRule(draft))

  async function refresh() {
    const r = draftToRule(draft)
    preview = r ? await RecorderService.Preview(r).catch((e) => ({ matching: 0, total: 0, error: errorText(e) })) : { matching: 0, total: 0 }
  }
  function open(e: MouseEvent & { currentTarget: HTMLElement }) {
    const r = e.currentTarget.getBoundingClientRect()
    draft = emptyDraft()
    preview = { matching: 0, total: 0 }
    error = ''
    panel = { x: r.left, y: r.bottom }
  }
  function pickKind(k: string) {
    draft = withKind(draft, k as RuleKind)
    void refresh()
  }
  function pickOp(op: string) {
    draft = withOp(draft, op as RuleOp)
    void refresh()
  }
  async function save(next: RecRule[]) {
    error = (await RecorderService.SetRules(next).catch((e) => errorText(e))) as string
    return !error
  }
  async function add() {
    if (rule && (await save([...rules, rule]))) panel = null
  }
  const flip = (id: string) => save(rules.map((r) => (r.id === id ? { ...r, off: !r.off } : r)))
  const drop = (id: string) => save(rules.filter((r) => r.id !== id))
</script>

<div class="rules" role="group" aria-label="Calls to leave out">
  {#each rules as r (r.id)}
    <span class="rule" class:off={r.off}>
      {#if r.builtin}
        <Button type="button" small variant="ghost" pressed={!r.off} title={about[r.builtin] ?? ''} onclick={() => flip(r.id)}>{r.label}</Button>
      {:else}
        <span class="word">{r.label}</span>
        <IconButton type="button" icon="close" size="xs" label="Stop ignoring: {r.label}" onclick={() => drop(r.id)} />
      {/if}
    </span>
  {/each}
  <Button type="button" small variant="ghost" onclick={open} aria-haspopup="dialog">+ add</Button>
</div>
{#if error && !panel}<p class="err" role="alert">{error}</p>{/if}

{#if panel}
  <Popover x={panel.x} y={panel.y} width={420} height={300} label="Leave out calls" onclose={() => (panel = null)}>
    <form class="panel" onsubmit={(e) => { e.preventDefault(); void add() }}>
      <strong>Leave out calls where…</strong>
      <div class="sentence">
        <Select size="sm" label="Look at" value={draft.kind} onchange={(e) => pickKind(e.currentTarget.value)}>
          {#each ruleKinds as k (k.kind)}<option value={k.kind}>{k.label}</option>{/each}
        </Select>
        <Select size="sm" label="Compare" value={draft.op} onchange={(e) => pickOp(e.currentTarget.value)}>
          {#each kind.ops as o (o.op)}<option value={o.op}>{o.label}</option>{/each}
        </Select>
        {#if picksType(draft)}
          <Select size="sm" label="Kind of answer" value={draft.value} onchange={(e) => { draft = { ...draft, value: e.currentTarget.value }; void refresh() }}>
            {#each typeClasses as t (t)}<option value={t}>{t}</option>{/each}
          </Select>
        {:else}
          <TextInput mono label={kind.label} placeholder={valueHint(draft.kind, draft.op).split('  ')[0]} bind:value={draft.value} oninput={() => void refresh()} />
        {/if}
      </div>
      <p class="hint">{valueHint(draft.kind, draft.op)}</p>
      <p class="preview" role="status" class:bad={!!preview.error}>{rule ? previewLine(preview) : ''}</p>
      {#if error}<p class="err" role="alert">{error}</p>{/if}
      <div class="actions">
        <Button type="button" onclick={() => (panel = null)}>Cancel</Button>
        <Button type="submit" variant="primary" disabled={!rule || !!preview.error}>Add rule</Button>
      </div>
    </form>
  </Popover>
{/if}

<style>
  .rules { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5); }
  .rule { display: inline-flex; align-items: center; border: 1px solid var(--line); border-radius: var(--r-pill); background: var(--sunk); font-size: var(--fs-sm); }
  .rule.off { opacity: 0.6; text-decoration: line-through; }
  .word { padding: var(--sp-0-5) var(--sp-2-5); }
  .panel { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); }
  .sentence { display: grid; grid-template-columns: auto auto 1fr; gap: var(--sp-2); align-items: center; }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .preview { margin: 0; min-height: 1.4em; font-size: var(--fs-sm); }
  .preview.bad, .err { color: var(--fail-text); }
  .err { margin: 0; font-size: var(--fs-sm); }
  .actions { display: flex; justify-content: flex-end; gap: var(--sp-2); }
</style>
