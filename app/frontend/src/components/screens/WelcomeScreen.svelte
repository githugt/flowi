<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import Mark from '../display/Mark.svelte'
  import Button from '../ui/Button.svelte'
  // The first launch's screen: what to do next, worked out from the workspace, with the
  // changelog folded away below. Later launches open the home page; this stays reachable from it and the Help menu.
  import { onMount, tick } from 'svelte'
  import { FLIGHT_MS, takeIntro, transformOnto, type Box } from '$lib/home/intro'
  import { WelcomeService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { live } from '$lib/app/live'
  import { promptNewEnvironment } from '$lib/menu/menus'
  import { tryExample } from '$lib/home/example'
  import type { TreeNode } from '$lib/app/types'
  import Markdown from '../display/Markdown.svelte'
  import Icon from '../display/Icon.svelte'
  import Logo from '../display/Logo.svelte'
  import Select from '../ui/Select.svelte'
  import { MODEL_LINE, checkAdded, welcomeSteps } from '$lib/home/welcome'
  import { startOf } from '$lib/home/home'
  import { recognise } from '$lib/request/paste'
  import { ui } from '$lib/app/ui.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  // The opening film plays over the screen; when it ends or is skipped, its icon becomes the logo and moves up while the
  // rest rises in.
  const reduced = typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches
  const seen = typeof sessionStorage === 'undefined' ? undefined : sessionStorage
  let phase = $state<'film' | 'arriving' | 'here'>(takeIntro(document.documentElement, reduced, seen) ? 'film' : 'here')
  let logo = $state<HTMLDivElement>()
  // Fetched only when it is going to play; if it cannot be, the screen is shown as it is.
  let Film = $state.raw<typeof import('./WelcomeIntro.svelte').default>()
  onMount(() => {
    if (phase !== 'film') return
    import('./WelcomeIntro.svelte').then((m) => (Film = m.default)).catch(() => (phase = 'here'))
  })
  async function arrive(icon: Box) {
    // The film can report again while it fades: a second turn of the wheel, or its clock running out.
    if (phase !== 'film') return
    phase = 'arriving'
    await tick()
    if (!logo) return
    logo.animate([{ transform: transformOnto(icon, logo.getBoundingClientRect()) }, { transform: 'none' }], { duration: FLIGHT_MS, easing: 'cubic-bezier(.65, 0, .25, 1)' })
  }

  interface WelcomeView {
    version: string
    whatsNew: string
  }
  let view = $state<WelcomeView | null>(null)
  onMount(() => live<WelcomeView>('welcome', () => WelcomeService.State(), (v) => (view = v)))

  const collections = $derived((app.tree?.roots ?? []).filter((n) => n.kind === 'collection' && !n.scratch))
  const environments = $derived(app.tree?.environments ?? [])
  const selected = $derived(app.tree?.selected ?? '')

  function firstOf(kind: string, nodes: TreeNode[]): TreeNode | undefined {
    for (const n of nodes) {
      if (n.kind === kind) return n
      const inner = firstOf(kind, n.children ?? [])
      if (inner) return inner
    }
  }
  const firstRequest = $derived(firstOf('request', collections))
  const firstFlow = $derived(firstOf('flow', collections))

  // Steps 3 and 4 read the real state: the journal holds what was sent and run, and a check is one written in a request
  // (the ones open now, or any added before: markCheckAdded). Before: both were always "not done".
  let sent = $state(false)
  const lastSent = $derived(app.panels.history[0]?.id ?? 0)
  $effect(() => {
    lastSent
    app.tree
    WelcomeService.Journal()
      .then((v) => (sent = !!(v)?.entries?.length))
      .catch(() => {})
  })
  const checked = $derived(checkAdded() || Object.values(app.requests).some((r) => !!r?.current?.Assert?.length))

  const steps = $derived(
    welcomeSteps({ collections: collections.map((c) => c.label), selectedEnv: selected ?? '', environments: environments.length, firstRequest: firstRequest?.label, firstFlow: firstFlow?.label, sent, checked }),
  )

  // The start box is Home's: an address or a curl command makes a try-out request, so a first request needs no collection.
  let typed = $state('')
  const intent = $derived(startOf(typed))
  async function startFrom(kind: string, text: string) {
    try {
      const secrets = await WorkspaceService.NewScratchFrom(kind, text)
      typed = ''
      if (secrets?.length) ui.toast(`A credential in the text was left out. Set ${secrets.join(', ')} in Secrets.`)
    } catch (e) {
      ui.fail(e)
    }
  }
  function pasted(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text/plain') ?? ''
    const kind = recognise(text)
    if (!kind || !(kind.id === 'curl' || kind.id === 'http')) return
    e.preventDefault()
    void startFrom(kind.id, text)
  }
  function enter() {
    if (intent === 'url' || intent === 'curl' || intent === 'http') void startFrom(intent, typed)
  }
  function newRequest() {
    if (intent === 'url' || intent === 'curl' || intent === 'http') return void startFrom(intent, typed)
    WorkspaceService.NewScratchRequest().catch(ui.fail)
  }
</script>

<div class="page" inert={phase === 'film'}>
 <div class="col" class:waiting={phase === 'film'} class:arriving={phase === 'arriving'}>
  <div class="hero">
    <div class="logo" bind:this={logo}><Logo size={56} /></div>
    <h1>Welcome to Flowi</h1>
    <p class="muted">Version {view?.version ?? ''} · your requests and flows stay on this machine</p>
  </div>

  <!-- The first path needs no collection: paste an address or a curl command, or run the example. -->
  <div class="start" onpaste={pasted}>
    <TextInput bind:value={typed} mono label="Send your first request" placeholder="Paste a URL or a curl command" onenter={enter} />
    <Button variant="primary" onclick={newRequest}>New request</Button>
  </div>
  <div class="try"><span class="muted">or</span><Button onclick={() => void tryExample()} title="A small collection with a demo server of its own: its flows run at once">Try the example</Button></div>

  <p class="muted model">{MODEL_LINE}</p>
  <h3><span>Get started</span><span class="progress">{steps.filter((x) => x.done).length} of {steps.length}</span></h3>
  <ol class="steps">
    {#each steps as s, i}
      <li class:done={s.done}>
        <span class="mark" aria-hidden="true"><Mark g={s.done ? '✓' : i + 1} /></span>
        <div class="body">
          <strong>{s.title}</strong>
          <span class="detail">{s.detail}</span>
        </div>
        {#if i === 0}
          <Button variant="secondary" onclick={() => app.openScreen('screen:manager', 'Collections')}>{s.done ? 'Collections' : 'Open…'}</Button>
        {:else if i === 1 && !s.done}
          {#if environments.length}
            <Select label="Environment" value="" onchange={(e) => app.selectEnvironment(e.currentTarget.value)}>
              <option value="" disabled>Choose…</option>
              {#each environments as name}<option value={name}>{name}</option>{/each}
            </Select>
          {:else}
            <Button variant="primary" disabled={!collections.length} onclick={promptNewEnvironment}>New environment…</Button>
          {/if}
        {:else if i === 2 && firstRequest}
          <Button variant={steps[0].done && steps[1].done ? 'primary' : 'secondary'} onclick={() => app.open(firstRequest!)}>Open {firstRequest.label}</Button>
        {/if}
      </li>
    {/each}
  </ol>

  <div class="cards">
    <button onclick={() => app.openScreen('screen:import', 'Import')}><span class="sq import"><Icon name="import" size="lg" /></span><strong>Import an API</strong><span>OpenAPI, AsyncAPI, Postman, Bruno, Insomnia, Hoppscotch, HAR, curl…</span></button>
  </div>
  <p class="muted usage">Usage reporting is off unless you choose otherwise. <Button variant="link" onclick={() => app.openScreen('screen:telemetry', 'Usage reporting')}>Change</Button></p>

  <div class="home"><Button variant="primary" onclick={() => app.openScreen('screen:home', 'Home')}>Go to Home</Button></div>

  {#if view?.whatsNew}
    <details use:folding class="news">
      <summary>What's new in this version</summary>
      <Markdown text={view.whatsNew} />
    </details>
  {/if}
 </div>
</div>

{#if phase === 'film' && Film}
  <Film onend={arrive} onfail={() => (phase = 'here')} />
{/if}

<style>
  .page { position: absolute; inset: 0; overflow: auto; padding: calc(var(--sp-8) + var(--sp-4)) var(--sp-8) calc(var(--sp-8) + var(--sp-4)); background: radial-gradient(ellipse 700px 420px at 50% 0%, var(--tint-accent), transparent 70%); }
  .col { max-width: 660px; margin: 0 auto; }
  .hero { display: flex; flex-direction: column; align-items: center; text-align: center; margin-bottom: var(--sp-6); }
  /* Above the rows rising in under it: the icon comes up from the middle of the screen, over them. */
  .logo { display: grid; position: relative; z-index: var(--z-lift); filter: drop-shadow(0 8px 20px color-mix(in srgb, var(--brand-bar-1) 30%, transparent)); }
  h1 { margin: var(--sp-4) 0 var(--sp-1); font-size: var(--fs-xl); font-weight: var(--fw-strong); letter-spacing: var(--ls-tight); }
  .muted { color: var(--muted); margin: 0; font-size: var(--fs-md); }
  h3 { margin: var(--sp-4) 0 var(--sp-2); font-size: var(--fs-xs); font-weight: var(--fw-strong); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); display: flex; justify-content: space-between; }
  .progress { font-weight: var(--fw-strong); letter-spacing: 0; text-transform: none; }
  .steps { list-style: none; margin: 0 0 var(--sp-6); padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .steps li { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-2-5) calc(var(--sp-3) + var(--sp-0-5)); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-xl); }
  .mark { flex: none; width: 22px; height: 22px; border-radius: 50%; display: grid; place-items: center; font-size: var(--fs-xs); font-weight: var(--fw-strong); border: 1px solid var(--line); color: var(--muted); }
  .done .mark { background: var(--ok); border-color: var(--ok); color: var(--on-accent); }
  .done strong { color: var(--muted); }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .detail { color: var(--muted); font-size: var(--fs-sm); }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: var(--sp-3); }
  .cards button { text-align: left; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-xl); padding: calc(var(--sp-3) + var(--sp-0-5)); font: inherit; display: flex; flex-direction: column; gap: var(--sp-1); }
  .sq { width: 32px; height: 32px; border-radius: var(--r-lg); display: grid; place-items: center; margin-bottom: var(--sp-1-5); }
  .cards .sq.import { background: var(--tint-accent); color: var(--accent); }
  .cards button:hover { background: var(--raised-3); }
  .cards span { color: var(--muted); font-size: var(--fs-sm); }
  .start { display: flex; gap: var(--sp-2); align-items: center; padding: var(--sp-3); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .start :global(.field) { flex: 1; min-width: 0; }
  .start :global(.field), .start :global(button) { height: 42px; }
  .try { display: flex; align-items: center; gap: var(--sp-2); margin: var(--sp-2) 0 var(--sp-4); }
  .usage { margin-top: var(--sp-3); font-size: var(--fs-sm); }
  .home { display: flex; justify-content: center; margin-top: var(--sp-6); }
  .news { margin-top: var(--sp-6); }
  .news summary { cursor: pointer; color: var(--muted); }
  .waiting { opacity: 0; }
  .arriving > :global(:not(.hero)), .arriving .hero > :not(.logo) { animation: welcome-rise 600ms var(--ease-out) 250ms both; }
  @keyframes welcome-rise { from { opacity: 0; transform: translateY(28px); } }
</style>
