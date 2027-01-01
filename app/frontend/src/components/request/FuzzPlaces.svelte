<script lang="ts">
  // Step one of the Fuzz tab: the places of the body that bad values can go, each with a tick (try it or leave it alone) and,
  // if wanted, bad values of its own. Go finds the places (the fuzz step's plan); this lists them and takes the choices.
  import { addedRow, valueLines, VALUE_EXAMPLES, VALUE_TEMPLATES, withLine, type PlaceRow } from '$lib/request/fuzz'
  import type { FuzzForm } from '$lib/request/fuzzform.svelte'
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import TextInput from '../ui/TextInput.svelte'

  let { form }: { form: FuzzForm } = $props()
  let adding = $state('')
  let addProblem = $state('')

  function add() {
    const path = adding.trim()
    if (!path) return
    if (form.rows.some((r) => r.path === path)) {
      addProblem = `${path} is already in the list.`
      return
    }
    addProblem = ''
    form.rows.push(addedRow(path))
    adding = ''
  }
  const mine = (r: PlaceRow) => valueLines(r.values).length
  const openRow = $derived(form.rows.find((r) => r.open))
</script>

<section class="places" aria-label="Where bad values go">
  <h3>1. Where bad values go</h3>
  <p class="hint">Each place in the body gets bad values of the usual kinds: the wrong type, empty, far too long, a quote that breaks SQL, markup, a path that climbs out of a folder. Untick a place to leave it alone, or give it values of your own.</p>

  {#if form.rows.length}
    <table>
      <caption class="sr">Places in the body</caption>
      <thead><tr><th scope="col"><span class="sr">Try</span></th><th scope="col">Place</th><th scope="col">Holds</th><th scope="col" class="n">Built-in tries</th><th scope="col"><span class="sr">Your own values</span></th></tr></thead>
      <tbody>
        {#each form.rows as r (r.path)}
          <tr class:off={!r.on}>
            <td><Checkbox bind:checked={r.on} label={`Try bad values in ${r.path}`} /></td>
            <th scope="row"><code>{r.path}</code></th>
            <td class="muted">{r.kind || 'not in the body'}</td>
            <td class="n muted">{!r.on ? 'left out' : r.only ? 'yours only' : r.kind ? r.tries : '–'}</td>
            <td class="act"><Button type="button" small variant="ghost" pressed={r.open} onclick={() => (r.open = !r.open)}>{mine(r) ? `Own values (${mine(r)})` : 'Own values'}</Button></td>
          </tr>
          {#if r.open}
            <tr class="edit">
              <td></td>
              <td colspan="4">
                <AreaField rows={3} label={`Bad values for ${r.path}, one to a line`} value={r.values} oninput={(t) => (r.values = t)} placeholder={'one value to a line, e.g.\n-1\nnull\n${long:5000}'} />
                <div class="line">
                  <Checkbox bind:checked={r.only}>Only these, not the built-in ones too</Checkbox>
                  <span class="chips">
                    {#each VALUE_TEMPLATES as t (t.text)}<Button type="button" small variant="ghost" title={t.says} onclick={() => (r.values = withLine(r.values, t.text))}><code>{t.text}</code></Button>{/each}
                  </span>
                </div>
                {#if !r.kind}<p class="hint">The body has no {r.path}: it is added to the body, when its parent is there, and sent with each of your values.</p>{/if}
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  {/if}

  <form class="add" onsubmit={(e) => { e.preventDefault(); add() }}>
    <TextInput bind:value={adding} label="A place to add, such as owner.email or tags[0]" placeholder="Add a place: owner.isAdmin" style="width: 18rem" />
    <Button type="submit" small>Add place</Button>
    {#if addProblem}<span class="bad" role="alert">{addProblem}</span>{/if}
  </form>

  <details class="help">
    <summary>How do I write values?</summary>
    <p>One value to a line. A line that is valid JSON is that value; anything else is text just as you typed it. Blank lines are skipped (write <code>""</code> for the empty text). Click one to add it{openRow ? ` to ${openRow.path}` : ' (open a place’s own values first)'}.</p>
    <ul class="examples">
      {#each VALUE_EXAMPLES as e (e.text)}
        <li><Button type="button" small variant="ghost" disabled={!openRow} onclick={() => openRow && (openRow.values = withLine(openRow.values, e.text))}><code>{e.text}</code></Button><span>{e.says}</span></li>
      {/each}
    </ul>
    <p>Inside text, these stand for what they say (they use <code>${'{…}'}</code> because <code>{'{{…}}'}</code> belongs to your flow's variables):</p>
    <ul class="examples">
      {#each VALUE_TEMPLATES as t (t.text)}
        <li><Button type="button" small variant="ghost" disabled={!openRow} onclick={() => openRow && (openRow.values = withLine(openRow.values, t.text))}><code>{t.text}</code></Button><span>{t.says}</span></li>
      {/each}
    </ul>
    <p>A place is written as in a failure: <code>owner.email</code>, <code>tags[0]</code>, <code>items[1].name</code>. Skipping a place skips what is under it.</p>
  </details>
</section>

<style>
  .places { display: flex; flex-direction: column; gap: var(--sp-2); }
  h3 { margin: 0; font-size: var(--fs-md); font-weight: var(--fw-strong); }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .muted { color: var(--muted); }
  table { border-collapse: collapse; width: 100%; font-size: var(--fs-sm); }
  th, td { padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); text-align: left; font-weight: normal; vertical-align: top; }
  thead th { color: var(--muted); }
  .n { text-align: right; font-variant-numeric: tabular-nums; }
  .act { text-align: right; white-space: nowrap; }
  tr.off th, tr.off td:not(:first-child):not(.act) { opacity: 0.55; }
  .edit td { background: var(--panel); }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2) var(--sp-3); margin-top: var(--sp-1-5); }
  .chips { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .add { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
  .bad { color: var(--fail-text); font-size: var(--fs-sm); }
  .help { font-size: var(--fs-sm); color: var(--muted); }
  .help summary { cursor: pointer; color: var(--text); }
  .help p { margin: var(--sp-2) 0 0; line-height: 1.45; }
  .help code { font-family: var(--mono); color: var(--text); }
  .examples { list-style: none; margin: var(--sp-2) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .examples li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-2); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
