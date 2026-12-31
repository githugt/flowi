<script lang="ts">
  // A small request as the window draws one, in the theme, accent, send colour, spacing and type the settings below choose.
  // Those settings apply to the whole window the moment they change; this shows them together in one place, and says which
  // setting moves which part, so a change here is never a guess.
  import Verb from '../display/Verb.svelte'
  import Code from '../code/Code.svelte'
  import { previewInfluences } from '$lib/settings/appearancepreview'
  import { optionLabel } from '$lib/settings/settingwords'
  import type { SettingView } from '$lib/app/types'

  let { all }: { all: SettingView[] } = $props()
  const send = $derived(all.find((f) => f.name === 'appearance.send_button')?.value)
  const body = JSON.stringify({ id: 42, name: 'Rex', good: true, owner: null, tags: ['good', 'dog'] }, null, 2)
  const influences = $derived(previewInfluences(all))
</script>

<figure class="preview" aria-label="Preview of the settings below">
  <div class="bar">
    <Verb verb="GET" />
    <span class="url">https://api.example.com/pets/<b>42</b></span>
    <span class="send" data-send={send}>Send</span>
  </div>
  <div class="resp">
    <span class="ok">200 OK</span><span class="muted">84 ms · 312 B</span>
  </div>
  <Code text={body} lang="json" />
  <figcaption>
    <p>This picture changes as you change these settings:</p>
    <ul>
      {#each influences as i (i.name)}
        <li><span class="what">{i.label}</span> <span class="val">{optionLabel(i.value)}</span> <span class="where">{i.where}</span></li>
      {/each}
    </ul>
    <p>Layout, Simple or Advanced, and animations change the window around it, not this picture.</p>
  </figcaption>
</figure>

<style>
  .preview { margin: var(--sp-3) 0 0; border: 1px solid var(--line); border-radius: var(--r-md); background: var(--panel); padding: var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-2); }
  .bar { display: flex; align-items: center; gap: var(--sp-2); }
  .url { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--mono); padding: var(--sp-1-5) var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--bg); }
  .url b { color: var(--accent); font-weight: var(--fw-strong); }
  .send { padding: 0 calc(var(--sp-3) + var(--sp-0-5)); line-height: 28px; border-radius: var(--r-md); background: var(--send-fill); color: var(--on-send); box-shadow: var(--send-edge), 0 4px 14px var(--send-glow); font-weight: var(--fw-strong); }
  .resp { display: flex; gap: var(--sp-3); align-items: baseline; }
  .ok { color: var(--ok-text); font-weight: var(--fw-strong); }
  .muted, figcaption { color: var(--muted); font-size: var(--fs-sm); }
  figcaption { margin: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  figcaption p { margin: 0; }
  figcaption ul { margin: 0; padding: 0; list-style: none; display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: var(--sp-0-5) var(--sp-3); }
  .what { color: var(--text); }
  .val { font-family: var(--mono); }
  .where::before { content: '· '; }
</style>
