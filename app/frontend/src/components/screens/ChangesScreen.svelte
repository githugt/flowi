<script lang="ts">
  // What a collection has changed since its last git commit, in Flowi's words: the requests, flows, environments and
  // authentications that differ, a difference for each, what uses them and what would stop working, and which new text
  // looks like a credential. It only reads. There is nothing here that stages, commits, reverts or switches: the commit
  // is made where the person makes commits.
  import { onMount } from 'svelte'
  import Button from '../ui/Button.svelte'
  import DiffLines from '../code/DiffLines.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import Icon from '../display/Icon.svelte'
  import Verb from '../display/Verb.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import { app } from '$lib/app/app.svelte'
  import { changeLines, changesCollection, findingTone, findingWord, impactTone, impactWord, itemPlace, itemSeverity, moveBlocked, moveQuestion, type Review, type ReviewFinding, type ReviewItem, type ReviewUser } from '$lib/collection/changes'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { latest } from '$lib/app/latest'
  import { CollectionService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  let { node }: { node: string } = $props()
  const id = $derived(changesCollection(node))

  let view = $state<Review | undefined>()
  let failed = $state('')
  let busy = $state(false)
  const stamp = latest()

  async function read() {
    const mine = stamp()
    busy = true
    try {
      const v = (await CollectionService.Changes(id))
      if (!mine()) return
      view = v
      failed = ''
    } catch (e) {
      if (mine()) failed = errorText(e)
    } finally {
      if (mine()) busy = false
    }
  }

  onMount(() => {
    // The files change in an editor or a terminal, not here: read again when the window comes back.
    const again = () => {
      if (!document.hidden) void read()
    }
    window.addEventListener('focus', again)
    document.addEventListener('visibilitychange', again)
    return () => {
      window.removeEventListener('focus', again)
      document.removeEventListener('visibilitychange', again)
    }
  })
  $effect(() => {
    void id
    void read()
  })

  const key = (it: ReviewItem) => `${it.kind}:${it.file}:${it.oldFile}`
  const items = $derived(view?.items ?? [])
  // The file whose changes are read at the right. It stays while the file is still among the changed ones (a refresh keeps
  // the person's place) and falls back to the first when it is not.
  let picked = $state('')
  const cur = $derived(items.find((i) => key(i) === picked) ?? items[0])
  const mark = (state: string) => (state === 'added' ? 'A' : state === 'deleted' ? 'D' : state === 'renamed' ? 'R' : 'M')
  const stateWord = (state: string) => (state === 'added' ? 'new' : state === 'deleted' ? 'deleted' : state === 'renamed' ? 'renamed' : 'edited')
  const stateTone = (state: string) => (state === 'added' ? 'ok' : state === 'deleted' ? 'fail' : state === 'renamed' ? 'info' : 'warn')
  // A change reads as added (all after), removed (all before) or edited, by the side it has text on.
  const changeTone = (c: { before: string; after: string }) => (!c.before ? 'ok' : !c.after ? 'fail' : 'warn')
  // The colour each level is drawn in: the edge of its card, its dot and its chip.
  const HUE: Record<string, string> = { ok: 'var(--c-green)', warn: 'var(--c-amber)', fail: 'var(--fail)', info: 'var(--c-blue)' }
  const hue = (level: string) => HUE[level] ?? 'var(--muted)'
  const summary = $derived(view?.state === 'ok' && items.length ? `${view.collection ? `${view.collection} · ` : ''}${view.headline}` : (view?.collection || 'What changed since the last commit. Nothing here changes the repository.'))

  function openNode(n: string) {
    const t = n && app.find(n)
    if (t) void app.open(t)
  }
  function openUser(u: ReviewUser) {
    if (u.kind === 'schedule') app.openScreen('screen:schedules', 'Schedules')
    else openNode(u.node)
  }
  // "Move to secrets": the value goes to the vault of the environment sends use, and the request reads {{secret.name}}. It writes
  // the request's file and the vault, never git, and asks first. The review is read again after, so the finding is gone.
  const env = $derived(app.tree?.selected ?? '')
  function moveToSecrets(it: ReviewItem, f: ReviewFinding) {
    const q = moveQuestion(f, env)
    ui.confirm(
      q.title,
      q.text,
      async () => {
        const moved = (await CollectionService.MoveToSecret(id, it.id, f.version, f.list, f.name, f.secret))
        ui.toast(`Moved to the secret ${moved.secret} in ${moved.environment}. The request now reads ${moved.reference}.`)
        await read()
      },
      'Move to secrets',
    )
  }
  const sevWord = (s: number) => (s === 2 ? 'Needs a look before a commit' : s === 1 ? 'Changes how something behaves' : '')
</script>

<ToolPage title="Changes" sub={summary} tone="var(--c-blue)">
  {#snippet actions()}
    <Button loading={busy} title="Read the collection and the last commit again" onclick={read}><Icon name="refresh" size="sm" />Refresh</Button>
  {/snippet}

  {#if failed}
    <p class="banner bad" role="alert">{failed}</p>
  {:else if !view}
    <!-- The checks and the first files are on their way: their place is held until they arrive. -->
    <div class="card"><Skeleton rows={6} label="Reading what changed" /></div>
  {:else if view.state === 'not-repository'}
    <div class="card"><EmptyState icon="archive" title="Not in a git repository" hint={view.message} /></div>
  {:else if view.state === 'no-git'}
    <div class="card"><EmptyState icon="alert" title="Git is not available" hint={view.message} /></div>
  {:else if view.state === 'failed'}
    <div class="card"><EmptyState icon="alert" title="The review could not be made" hint={view.message} /></div>
  {:else if !items.length}
    <div class="card" style:--edge="var(--c-green)">
      <p class="muted" role="status">{view.headline}</p>
      <EmptyState icon="checks" title={view.unborn ? 'Nothing here yet' : 'Nothing changed'} hint={view.unborn ? 'The repository has no commit, and this collection has no files to commit.' : 'Every file of this collection is the same as in the last commit.'} />
    </div>
  {:else}
    <h4>Before you commit</h4>
    <ul class="gate" aria-label="Before you commit">
      {#each view.gates as g (g.title)}
        <li class="card" style:--edge={hue(g.level)}>
          <span class="row"><span class="dot" style:background={hue(g.level)} aria-hidden="true"></span><b>{g.title}</b></span>
          <span class="sb">{g.detail}</span>
        </li>
      {/each}
    </ul>

    <div class="split cols">
      <div class="card flush lcol">
        <h4 class="listhead">Files<span class="count num">{items.length}</span></h4>
        <div class="files" role="group" aria-label="Changed files">
          {#each items as it (key(it))}
            {@const sev = itemSeverity(it)}
            <Button variant="ghost" aria-current={cur && key(cur) === key(it) ? 'true' : undefined} onclick={() => (picked = key(it))}>
              <span class="st {mark(it.state)}"><span aria-hidden="true">{mark(it.state)}</span><span class="sr-only">{it.stateLabel}</span></span>
              <span class="fb">
                <span class="nm">{#if it.kind === 'flow'}<Verb verb="FLOW" compact />{:else}<span class="chip" style:--c="var(--muted)">{it.kindLabel.toLowerCase()}</span>{/if}<span class="nt">{it.name}</span>
                  {#if it.secrets.length}<span class="flag" title="Looks like a credential"><Icon name="key" size="sm" /><span class="sr-only">Possible credential</span></span>
                  {:else if sev === 2}<span class="flag" title={sevWord(sev)}><Icon name="alert" size="sm" /><span class="sr-only">{sevWord(sev)}</span></span>{/if}
                </span>
                <span class="sum">{it.summary}</span>
              </span>
            </Button>
          {/each}
        </div>
      </div>

      <div class="col">
        {#if cur}
          {#key key(cur)}
            <div class="pane pop-in">
              <div class="row wrap hdr2">
                <span class="chip" style:--c={hue(stateTone(cur.state))}>{stateWord(cur.state)}</span>
                <h3>{#if cur.kind === 'flow'}<Verb verb="FLOW" />{' '}{/if}{cur.name}</h3>
                <span class="where">{itemPlace(cur)}</span>
                <span class="grow"></span>
                {#if cur.node}<Button small title="Open it in a tab" onclick={() => openNode(cur.node)}>Open {cur.kindLabel.toLowerCase()}</Button>{/if}
              </div>

              {#if cur.problem}
                <p class="imp fail" role="alert"><Icon name="alert" size="sm" /><span>{cur.problem}</span></p>
              {:else if cur.formatOnly}
                <div class="card"><p class="what">Only comments or formatting changed. What the file does is the same.</p></div>
              {/if}

              {#each cur.changes as c, i (i)}
                <div class="card" style:--edge={hue(changeTone(c))}>
                  <h4>{c.section}{#if c.version} · version {c.version}{/if}</h4>
                  <p class="what">{c.label}</p>
                  <div class="diff"><DiffLines flush lines={changeLines(c)} label={c.label} maxHeight={180} /></div>
                  {#if c.detail}<p class="muted small">{c.detail}</p>{/if}
                </div>
              {/each}

              {#if cur.secrets.length}
                <div class="card" style:--edge="var(--fail)">
                  <h4>Secrets check</h4>
                  {#each cur.secrets as f, i (i)}
                    <div class="imp {findingTone(f.level)}">
                      <Icon name="key" size="sm" />
                      <span class="body">
                        <b>{findingWord(f.level)}: {f.where}</b>
                        <span class="sb">{f.why}</span>
                        <span class="sb">{f.hint}</span>
                        {#if f.movable}
                          {@const blocked = moveBlocked(f, env)}
                          <span class="acts"><Button small disabled={!!blocked} title={blocked || `Keep the value in the ${env} vault as ${f.secret}, and write {{secret.${f.secret}}} in the request`} onclick={() => moveToSecrets(cur, f)}>Move to secrets…</Button></span>
                        {/if}
                      </span>
                    </div>
                  {/each}
                </div>
              {/if}

              {#if cur.impact.length}
                <div class="card" style:--edge={hue(impactTone(cur.impact[0].level))}>
                  <h4>Impact</h4>
                  {#each cur.impact as im, i (i)}
                    <div class="imp {impactTone(im.level)}">
                      <span class="badge">{impactWord(im.level)}</span>
                      <span class="body">
                        <span>{im.text}</span>
                        {#if im.users.length}
                          <span class="users">
                            {#each im.users as u, j (j)}
                              {#if u.node || u.kind === 'schedule'}
                                <Button variant="link" small title={`Open ${u.name}`} onclick={() => openUser(u)}>{u.name}{u.step ? `, step ${u.step}` : ''}</Button>
                              {:else}
                                <span class="user">{u.name}{u.step ? `, step ${u.step}` : ''}</span>
                              {/if}
                            {/each}
                          </span>
                        {/if}
                      </span>
                    </div>
                  {/each}
                </div>
              {/if}

              <p class="muted small">This screen reads the repository and changes nothing in it. Make the commit in your own git client or terminal.</p>
            </div>
          {/key}
        {/if}
      </div>
    </div>
  {/if}
</ToolPage>

<style>
  .gate { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fit, minmax(230px, 1fr)); gap: var(--sp-3); }
  .gate .card { gap: var(--sp-1); }
  .sb { display: block; color: var(--muted); font-size: var(--fs-sm); white-space: pre-line; }
  .cols { grid-template-columns: minmax(260px, 340px) minmax(0, 1fr); }
  /* The list of files stays in view while the changes of one are read. */
  .lcol { position: sticky; top: var(--sp-2); max-height: 75vh; overflow: auto; }
  .listhead { padding: var(--sp-2-5) var(--sp-3) var(--sp-1); display: flex; justify-content: space-between; }
  .files { display: flex; flex-direction: column; padding-bottom: var(--sp-1-5); }
  /* A file is a row of the list; the one read beside it is tinted. The Button is the control; its look here is a list row's. */
  :global(.tk) .files :global(button.ghost) { display: grid; grid-template-columns: 22px 1fr; gap: var(--sp-2); justify-content: stretch; align-items: start; width: calc(100% - 12px); height: auto; min-height: 0; margin: 0 var(--sp-1-5); padding: var(--sp-1-5) var(--sp-2); text-align: left; white-space: normal; font-weight: inherit; color: var(--text); }
  :global(.tk) .files :global(button.ghost:hover:not(:disabled)) { background: var(--tint-hover); filter: none; }
  :global(.tk) .files :global(button.ghost[aria-current='true']) { background: var(--tint-sel); }
  .st { width: 20px; height: 18px; margin-top: 1px; display: grid; place-items: center; border-radius: var(--r-sm); font: var(--fw-bold) var(--fs-xs) var(--mono); }
  .st.M { background: var(--warn-t); color: var(--warn); }
  .st.A { background: var(--ok-t); color: var(--ok); }
  .st.D { background: var(--fail-t); color: var(--fail-text); }
  .st.R { background: var(--info-t); color: var(--info); }
  .fb { min-width: 0; display: flex; flex-direction: column; }
  .nm { display: flex; align-items: center; gap: var(--sp-1-5); font-weight: var(--fw-strong); min-width: 0; }
  .nt { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .flag { flex: none; display: inline-flex; color: var(--fail-text); }
  .fb .sum { color: var(--muted); font-size: var(--fs-sm); line-height: 1.4; margin-top: 1px; font-weight: var(--fw-normal); }
  .pane { display: flex; flex-direction: column; gap: var(--sp-2-5); min-width: 0; }
  .hdr2 h3 { overflow-wrap: anywhere; }
  .where { color: var(--muted); font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .what { line-height: 1.5; }
  .diff :global(pre) { border: 1px solid var(--line); border-radius: var(--r-md); }
  .imp { display: flex; gap: var(--sp-2); align-items: flex-start; margin: 0; padding: var(--sp-2) var(--sp-2-5); border-radius: var(--r-md); font-size: var(--fs-sm); line-height: 1.5; }
  .imp.fail { background: var(--fail-t); }
  .imp.warn { background: var(--warn-t); }
  .imp.info { background: var(--info-t); }
  .imp .body { display: flex; flex-direction: column; min-width: 0; }
  .acts { display: block; margin-top: var(--sp-1); }
  .badge { flex: none; font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .imp.fail .badge, .imp.fail > :global(svg) { color: var(--fail-text); }
  .imp.warn .badge, .imp.warn > :global(svg) { color: var(--warn); }
  .imp.info .badge { color: var(--info); }
  .users { display: flex; flex-wrap: wrap; gap: var(--sp-0-5) var(--sp-3); }
  .user { color: var(--muted); }
  @container (max-width: 900px) {
    .cols { grid-template-columns: minmax(0, 1fr); }
    .lcol { position: static; max-height: 40vh; }
  }
</style>
