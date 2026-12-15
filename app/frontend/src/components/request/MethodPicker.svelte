<script lang="ts">
  import Button from '../ui/Button.svelte'
  import { listKeyTarget } from '$lib/keys/listkeys'
  import { contains } from '$lib/format/fold'
  import { isEnter } from '$lib/keys/enterkey'
  // The method of a gRPC request: a field to type it in, and a list of the schema's methods under
  // their services, each with the kind of call. It replaced a datalist, which the window wrapped at
  // the slash, so long names showed only "package.Service/", and which could show no kinds.
  import Icon from '../display/Icon.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import { plural } from '$lib/format/plural'
  import { sourceKey } from '$lib/request/methodsource'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { GRPCInfo, GRPCMethod } from '$lib/app/types'

  let { node, info }: { node: string; info: GRPCInfo } = $props()

  let open = $state(false)
  let query = $state('')
  let text = $state('')
  let focused = $state(false)
  let loading = $state(false)
  let active = $state(0)
  let list = $state<HTMLElement>()

  // The field shows the saved method unless it is being typed in.
  $effect(() => {
    if (!focused) text = info.block.Method
  })
  // An answer (methods or an error) ends the loading; other request events leave it.
  const answer = $derived(info.methods.map((m) => m.full).join('\n') + '\u0000' + (info.methodsError ?? ''))
  $effect(() => {
    void answer
    loading = false
  })

  const kinds: Record<string, [string, string]> = {
    unary: ['rpc-unary', 'Unary: one message each way'],
    server: ['rpc-server', 'Server streaming: the server answers with a stream'],
    client: ['rpc-client', 'Client streaming: a stream is sent'],
    bidi: ['rpc-bidi', 'Bidirectional streaming'],
  }
  const kindOf = (m: GRPCMethod) => (m.clientStream ? (m.serverStream ? 'bidi' : 'client') : m.serverStream ? 'server' : 'unary')

  const shown = $derived.by(() => {
    const q = query.trim()
    return q ? info.methods.filter((m) => contains(m.full, q)) : info.methods
  })
  const groups = $derived.by(() => {
    const out: { service: string; methods: GRPCMethod[] }[] = []
    for (const m of shown) {
      const g = out.find((x) => x.service === m.service)
      if (g) g.methods.push(m)
      else out.push({ service: m.service, methods: [m] })
    }
    return out
  })

  // Where the list on screen came from; '' while nothing was loaded yet.
  let loadedFrom = ''
  const key = $derived(sourceKey(info.block))
  function load() {
    loading = true
    loadedFrom = key
    RequestService.LoadMethods(node)
  }
  // A changed server or .proto list makes the loaded methods (or the loaded error) stale: load again once typing stops.
  $effect(() => {
    const now = key
    if (!loadedFrom && (info.methods.length || info.methodsError)) loadedFrom = now
    if (!loadedFrom || now === loadedFrom || !now) return
    const t = setTimeout(load, 500)
    return () => clearTimeout(t)
  })
  function show() {
    open = true
    query = ''
    active = Math.max(0, info.methods.findIndex((m) => m.full === info.block.Method))
    if ((!info.methods.length && !info.methodsError) || (loadedFrom && loadedFrom !== key)) if (!loading) load()
  }
  function pick(m: GRPCMethod) {
    open = false
    text = m.full
    RequestService.PickMethod(node, m.full)
  }
  function type(value: string) {
    text = query = value
    open = true
    active = 0
    RequestService.SetGRPC(node, { ...info.block, Method: value })
  }
  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape' && open) {
      open = false
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      if (!open) show()
      else active = listKeyTarget(e.key, active, shown.length)!
      queueMicrotask(() => list?.querySelector('.on')?.scrollIntoView({ block: 'nearest' }))
    } else if (isEnter(e) && open && shown[active]) {
      pick(shown[active])
    } else {
      return
    }
    e.preventDefault()
  }
  async function generate() {
    open = false
    try {
      const g = await RequestService.GenerateRequests(node)
      const skipped = g.skipped.length ? ` Skipped: ${g.skipped.join('; ')}` : ''
      ui.toast(`${plural(g.created, 'request')} made under grpc/.${skipped}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  const sourceText = $derived(info.source === 'files' ? 'Using .proto files.' : 'Using server reflection.')
  const loadingText = $derived(info.source === 'files' ? 'Reading the .proto files…' : 'Asking the server for its methods…')
</script>

<svelte:window onpointerdown={() => (open = false)} />

<div class="picker" onpointerdown={(e) => e.stopPropagation()} role="presentation">
  <div class="field" class:focus={focused || open}>
    <input
      class="mono"
      value={text}
      placeholder="package.Service/Method"
      spellcheck="false"
      autocomplete="off"
      role="combobox"
      aria-expanded={open}
      aria-controls="grpc-methods"
      aria-label="Method"
      onfocus={() => (focused = true)}
      onblur={() => (focused = false)}
      onclick={() => !open && show()}
      oninput={(e) => type(e.currentTarget.value)}
      onkeydown={keys}
    />
    <button class="toggle" type="button" aria-label="Choose a method" title="Choose a method" onclick={() => (open ? (open = false) : show())}><Icon name="chevd" size="xs" /></button>
  </div>
  {#if open}
    <div class="pop pop-in" id="grpc-methods" role="listbox" bind:this={list}>
      <div class="rows">
        {#if loading}
          <p class="note">{loadingText}</p>
        {:else if info.methodsError}
          <p class="note err">{info.methodsError}</p>
        {:else if !info.methods.length}
          <p class="note">No methods loaded.</p>
        {:else if !shown.length}
          <p class="note">No method matches “{query}”.</p>
        {/if}
        {#if !loading}
          {#each groups as g}
            <div class="service">{g.service}</div>
            {#each g.methods as m}
              {@const k = kinds[kindOf(m)]}
              <button
                type="button"
                role="option"
                aria-selected={m.full === info.block.Method}
                class:on={shown[active] === m}
                class:current={m.full === info.block.Method}
                title={m.input ? `${m.input} → ${m.output}` : m.full}
                onpointerenter={() => (active = shown.indexOf(m))}
                onclick={() => pick(m)}
              >
                <span class="kind" title={k[1]}><Icon name={k[0]} size="md" /></span>
                <span class="name">{m.name}</span>
                {#if m.full === info.block.Method}<span class="tick" aria-hidden="true"><Icon name="check" size="xs" /></span>{/if}
              </button>
            {/each}
          {/each}
        {/if}
      </div>
      <div class="foot">
        <span class="muted">{sourceText}</span>
        <button type="button" class="icon" title="Reload methods" aria-label="Reload methods" onclick={load}><Icon name="refresh" size="sm" /></button>
        <span class="grow"></span>
        <Button type="button" variant="link" disabled={!info.methods.length} title="Make a request for each method, under grpc/" onclick={generate}>Generate collection</Button>
      </div>
    </div>
  {/if}
</div>

<style>
  .picker { position: relative; flex: 1; min-width: 0; }
  .field {
    display: flex; align-items: center; height: 100%; min-height: 30px;
    background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md);
  }
  .field.focus { border-color: var(--accent); }
  input { flex: 1; min-width: 0; background: none; border: 0; outline: none; color: var(--text); padding: var(--sp-1-5) var(--sp-2); font: inherit; -webkit-user-select: text; user-select: text; }
  input.mono { font-family: var(--mono); font-size: var(--fs-sm); }
  .toggle { display: inline-flex; align-items: center; background: none; border: 0; color: var(--muted); padding: 0 var(--sp-2); align-self: stretch; }
  .toggle:hover { color: var(--text); }
  .pop {
    position: absolute; top: calc(100% + 4px); left: 0; z-index: 30; width: max(100%, 380px);
    display: flex; flex-direction: column; background: var(--raised); border: 1px solid var(--line);
    border-radius: var(--r-lg); box-shadow: var(--shadow);
  }
  .rows { max-height: 380px; overflow: auto; padding: var(--sp-1); }
  .service { padding: var(--sp-2) var(--sp-2) var(--sp-1); font-size: var(--fs-sm); color: var(--muted); font-family: var(--mono); overflow-wrap: anywhere; }
  .rows button {
    width: 100%; display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2) var(--sp-1-5) var(--sp-3); text-align: left;
    background: none; border: 0; border-radius: var(--r-sm); color: var(--text); font: inherit;
  }
  .rows button.on { background: var(--tint-sel); }
  .rows button.current .name { font-weight: var(--fw-strong); }
  .kind { display: grid; place-items: center; color: var(--accent); flex: none; }
  .name { font-family: var(--mono); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .tick { margin-left: auto; color: var(--accent); }
  .note { margin: 0; padding: var(--sp-2-5) var(--sp-3); color: var(--muted); }
  .note.err { color: var(--fail-text); white-space: pre-wrap; }
  .foot { display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1-5) var(--sp-2); border-top: 1px solid var(--line); font-size: var(--fs-sm); }
  .grow { flex: 1; }
  .icon { display: grid; place-items: center; background: none; border: 0; color: var(--muted); padding: var(--sp-1); border-radius: var(--r-sm); }
  .icon:hover { color: var(--text); background: var(--tint-hover); }
</style>
