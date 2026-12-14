<script lang="ts">
  // What a collection has changed since its last git commit, in Flowi's words: the requests, flows, environments and
  // authentications that differ, a difference for each, what uses them and what would stop working, and which new text
  // looks like a credential. It only reads. There is nothing here that stages, commits, reverts or switches: the commit
  // is made where the person makes commits.
  import { onMount } from 'svelte'
  import Button from './Button.svelte'
  import DiffLines from './DiffLines.svelte'
  import EmptyState from './EmptyState.svelte'
  import Icon from './Icon.svelte'
  import Verb from './Verb.svelte'
  import Skeleton from './Skeleton.svelte'
  import { app } from './lib/app.svelte'
  import { changeLines, changesCollection, findingTone, findingWord, impactTone, impactWord, itemPlace, itemSeverity, moveBlocked, moveQuestion, type Review, type ReviewFinding, type ReviewItem, type ReviewUser } from './lib/changes'
  import { ui } from './lib/ui.svelte'
  import { errorText } from './lib/errors'
  import { latest } from './lib/latest'
  import { CollectionService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'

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
      const v = (await CollectionService.Changes(id)) as unknown as Review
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
        const moved = (await CollectionService.MoveToSecret(id, it.id, f.version, f.list, f.name, f.secret)) as unknown as { secret: string; environment: string; reference: string }
        ui.toast(`Moved to the secret ${moved.secret} in ${moved.environment}. The request now reads ${moved.reference}.`)
        await read()
      },
      'Move to secrets',
    )
  }
  const sevWord = (s: number) => (s === 2 ? 'Needs a look before a commit' : s === 1 ? 'Changes how something behaves' : '')
</script>

<div class="wrap">
  <div class="top">
    <h1>Changes</h1>
    {#if view && view.state === 'ok' && items.length}<span class="muted" role="status">{view.collection ? `${view.collection} · ` : ''}{view.headline}</span>
    {:else if view?.collection}<span class="muted">{view.collection}</span>{/if}
    <span class="sp"></span>
    <Button loading={busy} title="Read the collection and the last commit again" onclick={read}>Refresh</Button>
  </div>

  {#if failed}
    <div class="solo"><p class="err" role="alert">{failed}</p></div>
  {:else if !view}
    <!-- The checks and the first files are on their way: their place is held until they arrive. -->
    <div class="solo"><Skeleton rows={6} label="Reading what changed" /></div>
  {:else if view.state === 'not-repository'}
    <div class="solo"><EmptyState icon="archive" title="Not in a git repository" hint={view.message} /></div>
  {:else if view.state === 'no-git'}
    <div class="solo"><EmptyState icon="alert" title="Git is not available" hint={view.message} /></div>
  {:else if view.state === 'failed'}
    <div class="solo"><EmptyState icon="alert" title="The review could not be made" hint={view.message} /></div>
  {:else if !items.length}
    <div class="solo">
      <p class="muted" role="status">{view.headline}</p>
      <EmptyState icon="checks" title={view.unborn ? 'Nothing here yet' : 'Nothing changed'} hint={view.unborn ? 'The repository has no commit, and this collection has no files to commit.' : 'Every file of this collection is the same as in the last commit.'} />
    </div>
  {:else}
    <div class="cols">
      <div class="lcol">
        <p class="sec">Before you commit</p>
        <ul class="gate" aria-label="Before you commit">
          {#each view.gates as g (g.title)}
            <li class="g">
              <span class="ic"><span class="dot {g.level}" aria-hidden="true"></span></span>
              <span class="tx"><b>{g.title}</b><span class="sb">{g.detail}</span></span>
            </li>
          {/each}
        </ul>
        <p class="sec">Files<span class="count num">{items.length}</span></p>
        <div class="files" role="group" aria-label="Changed files">
          {#each items as it (key(it))}
            {@const sev = itemSeverity(it)}
            <Button variant="ghost" aria-current={cur && key(cur) === key(it) ? 'true' : undefined} onclick={() => (picked = key(it))}>
              <span class="st {mark(it.state)}"><span aria-hidden="true">{mark(it.state)}</span><span class="sr-only">{it.stateLabel}</span></span>
              <span class="fb">
                <span class="nm">{#if it.kind === 'flow'}<Verb verb="FLOW" compact />{:else}<span class="chip">{it.kindLabel.toLowerCase()}</span>{/if}<span class="nt">{it.name}</span>
                  {#if it.secrets.length}<span class="flag" title="Looks like a credential"><Icon name="key" size="sm" /><span class="sr-only">Possible credential</span></span>
                  {:else if sev === 2}<span class="flag" title={sevWord(sev)}><Icon name="alert" size="sm" /><span class="sr-only">{sevWord(sev)}</span></span>{/if}
                </span>
                <span class="sum">{it.summary}</span>
              </span>
            </Button>
          {/each}
        </div>
      </div>

      <div class="rcol">
        {#if cur}
          {#key key(cur)}
            <div class="pane pop-in">
              <div class="hdr2">
                <span class="chip {stateTone(cur.state)}">{stateWord(cur.state)}</span>
                <h2>{#if cur.kind === 'flow'}<Verb verb="FLOW" />{' '}{/if}{cur.name}</h2>
                <span class="where">{itemPlace(cur)}</span>
                <span class="sp"></span>
                {#if cur.node}<Button small variant="ghost" title="Open it in a tab" onclick={() => openNode(cur.node)}>Open {cur.kindLabel.toLowerCase()}</Button>{/if}
              </div>

              {#if cur.problem}
                <p class="imp fail" role="alert"><Icon name="alert" size="sm" /><span>{cur.problem}</span></p>
              {:else if cur.formatOnly}
                <div class="card"><div class="cb"><p class="what">Only comments or formatting changed. What the file does is the same.</p></div></div>
              {/if}

              {#each cur.changes as c, i (i)}
                <div class="card">
                  <div class="ch"><span class="dot {changeTone(c)}" aria-hidden="true"></span><span class="kind">{c.section}{#if c.version} · version {c.version}{/if}</span></div>
                  <div class="cb">
                    <p class="what">{c.label}</p>
                    <DiffLines flush lines={changeLines(c)} label={c.label} maxHeight={180} />
                    {#if c.detail}<p class="detail">{c.detail}</p>{/if}
                  </div>
                </div>
              {/each}

              {#if cur.secrets.length}
                <div class="card">
                  <div class="ch"><span class="dot fail" aria-hidden="true"></span><span class="kind">Secrets check</span></div>
                  <div class="cb">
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
                </div>
              {/if}

              {#if cur.impact.length}
                <div class="card">
                  <div class="ch"><span class="dot {impactTone(cur.impact[0].level)}" aria-hidden="true"></span><span class="kind">Impact</span></div>
                  <div class="cb">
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
                </div>
              {/if}

              <p class="foot">This screen reads the repository and changes nothing in it. Make the commit in your own git client or terminal.</p>
            </div>
          {/key}
        {/if}
      </div>
    </div>
  {/if}
</div>

<style>
  .wrap { position: absolute; inset: 0; display: flex; flex-direction: column; }
  .top { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-2-5) calc(var(--sp-3) + var(--sp-0-5)); border-bottom: 1px solid var(--line); flex: none; flex-wrap: wrap; }
  h1 { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .sp { flex: 1; }
  .muted { color: var(--muted); margin: 0; }
  .err { color: var(--fail-text); margin: 0; }
  .solo { flex: 1; min-height: 0; overflow: auto; padding: calc(var(--sp-3) + var(--sp-0-5)) calc(var(--sp-4) + var(--sp-0-5)) var(--sp-6); max-width: 820px; }
  .cols { flex: 1; min-height: 0; display: flex; }
  .lcol { width: 360px; flex: none; border-right: 1px solid var(--line); overflow: auto; display: flex; flex-direction: column; }
  .rcol { flex: 1; min-width: 0; overflow: auto; padding: calc(var(--sp-3) + var(--sp-0-5)) calc(var(--sp-4) + var(--sp-0-5)) var(--sp-6); }
  .sec { margin: 0; padding: var(--sp-2) var(--sp-3) var(--sp-1); font: var(--fw-bold) var(--fs-xs) var(--font, system-ui); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); display: flex; align-items: center; }
  .gate { list-style: none; margin: var(--sp-1-5) var(--sp-2-5) var(--sp-2); padding: 0; border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); overflow: hidden; }
  .g { display: grid; grid-template-columns: 18px 1fr; gap: var(--sp-2); padding: var(--sp-2) var(--sp-2-5); border-bottom: 1px solid var(--line); align-items: start; }
  .g:last-child { border-bottom: 0; }
  .g .ic { margin-top: var(--sp-1-5); }
  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); flex: none; }
  .dot.ok { background: var(--ok); }
  .dot.warn { background: var(--warn); }
  .dot.fail { background: var(--fail); }
  .dot.info { background: var(--info); }
  .tx { line-height: 1.4; }
  .tx b { font-weight: var(--fw-strong); }
  .sb { display: block; color: var(--muted); font-size: var(--fs-sm); white-space: pre-line; }
  .acts { display: block; margin-top: var(--sp-1); }
  /* A file is a row of the list at the left; the one read at the right is tinted. The Button is the control; its look here is a list row's. */
  .files :global(button.ghost) { display: grid; grid-template-columns: 22px 1fr; gap: var(--sp-2); align-items: start; width: calc(100% - 12px); min-height: 0; margin: 0 var(--sp-1-5); padding: var(--sp-1-5) var(--sp-2); text-align: left; white-space: normal; font-weight: inherit; color: var(--text); }
  .files :global(button.ghost:hover:not(:disabled)) { background: var(--tint-hover); }
  .files :global(button.ghost[aria-current='true']) { background: var(--tint-sel); }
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
  .chip { display: inline-flex; align-items: center; flex: none; padding: 0 var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 18px; background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); white-space: nowrap; font-weight: var(--fw-normal); }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .chip.fail { background: var(--fail-t); color: var(--fail-text); }
  .chip.warn { background: var(--warn-t); color: var(--warn); }
  .chip.info { background: var(--info-t); color: var(--info); }
  .hdr2 { display: flex; align-items: center; gap: var(--sp-2-5); margin: 0 0 var(--sp-3); max-width: 820px; }
  .hdr2 h2 { margin: 0; font-size: var(--fs-lg); }
  .where { color: var(--muted); font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .card { max-width: 820px; margin: 0 0 var(--sp-3); border: 1px solid var(--line); background: var(--panel); border-radius: var(--r-lg); overflow: hidden; }
  .ch { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); background: var(--raised); }
  .kind { color: var(--muted); font: var(--fw-bold) var(--fs-xs) var(--font, system-ui); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .cb { padding: var(--sp-2-5) var(--sp-3); }
  .what { margin: 0 0 var(--sp-2); font-size: var(--fs-md); line-height: 1.5; }
  .cb :global(pre) { border: 1px solid var(--line); border-radius: var(--r-md); }
  .detail { margin: var(--sp-2) 0 0; color: var(--muted); font-size: var(--fs-sm); }
  .imp { display: flex; gap: var(--sp-2); align-items: flex-start; margin: var(--sp-2) 0 0; padding: var(--sp-2) var(--sp-2-5); border-radius: var(--r-md); font-size: var(--fs-sm); line-height: 1.5; }
  .imp:first-child { margin-top: 0; }
  .imp.fail { background: var(--fail-t); }
  .imp.warn { background: var(--warn-t); }
  .imp.info { background: var(--info-t); }
  .imp .body { display: flex; flex-direction: column; min-width: 0; }
  .badge { flex: none; font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .imp.fail .badge, .imp.fail > :global(svg) { color: var(--fail-text); }
  .imp.warn .badge, .imp.warn > :global(svg) { color: var(--warn); }
  .imp.info .badge { color: var(--info); }
  .users { display: flex; flex-wrap: wrap; gap: var(--sp-0-5) var(--sp-3); }
  .user { color: var(--muted); }
  .foot { margin: var(--sp-3) 0 0; max-width: 70ch; color: var(--muted); font-size: var(--fs-sm); }
</style>
