<script lang="ts">
  // The Network tab: what happened to the request on its way, laid out by Go (vm.NetworkOf) for every kind of request.
  // A headline says how the request travelled, the story runs in steps down a line, each coloured by how it went, and
  // the facts that explain it sit in cards beside the certificates the server showed. The headers, the body and the
  // bars of the Timing tab are not repeated here.
  import type { ResponseView } from '$lib/app/types'
  import Icon from '../display/Icon.svelte'

  let { net }: { net: ResponseView['network'] } = $props()

  // One icon for each stage of the story.
  const STAGE_ICON: Record<string, string> = {
    lookup: 'globe', connect: 'bolt', tls: 'lock', redirect: 'elbow', request: 'send', wait: 'clock',
    response: 'down', attempt: 'refresh', call: 'grpc', run: 'play',
  }
  const KIND_LABEL: Record<string, string> = { http: 'HTTP', grpc: 'gRPC', async: 'Messaging', db: 'Database', file: 'Data file' }
  const toneOf = (t?: string) => t || 'plain'
</script>

<div class="net">
  <header class="head {toneOf(net.tone)}">
    <span class="kind">{KIND_LABEL[net.kind] ?? net.kind}</span>
    <code class="line">{net.headline}</code>
  </header>

  {#if net.steps.length}
    <ol class="steps" aria-label="What happened, in order">
      {#each net.steps as s, i (i)}
        <li class="step {toneOf(s.tone)}">
          <span class="node" aria-hidden="true"><Icon name={STAGE_ICON[s.stage] ?? 'info'} size="xs" /></span>
          <div class="what">
            <span class="title">{s.title}</span>
            {#if s.detail}<span class="detail">{s.detail}</span>{/if}
          </div>
          {#if s.took}<span class="took">{s.took}</span>{/if}
        </li>
      {/each}
    </ol>
  {/if}

  {#if net.sections.length}
    <div class="cards">
      {#each net.sections as sec (sec.id)}
        <section class="card {toneOf(sec.tone)}" aria-label={sec.title}>
          <h4><span class="dot" aria-hidden="true"></span>{sec.title}</h4>
          <dl>
            {#each sec.facts as f, i (i)}
              <dt>{f.label}</dt>
              <dd class={toneOf(f.tone)} class:mono={f.mono}>
                {f.value}
                {#each f.more ?? [] as m}<span class="more">{m}</span>{/each}
              </dd>
            {/each}
          </dl>
        </section>
      {/each}
    </div>
  {/if}

  {#if net.certs.length}
    <h4 class="chain">Certificates the server showed</h4>
    <ol class="certs">
      {#each net.certs as c, i (i)}
        <li class="cert {toneOf(c.tone)}">
          <div class="top">
            <span class="role">{c.role}</span>
            <strong class="subject">{c.subject}</strong>
            <span class="expiry {toneOf(c.tone)}">{c.expiry}</span>
          </div>
          <div class="sub">
            <span>Issued by <b>{c.issuer}</b></span>
            <span>{c.valid}</span>
            {#if c.key}<span class="mono">{c.key}</span>{/if}
            {#if c.signed}<span class="mono">{c.signed}</span>{/if}
          </div>
          {#if c.names?.length}<div class="names">{#each c.names as n}<span class="name">{n}</span>{/each}</div>{/if}
        </li>
      {/each}
    </ol>
  {/if}

  {#if net.note}<p class="note"><Icon name="info" size="xs" /> {net.note}</p>{/if}
</div>

<style>
  .net { display: flex; flex-direction: column; gap: var(--sp-3); padding: var(--sp-1) 0 var(--sp-3); min-width: 0; }
  .mono, .line, .detail.mono { font-family: var(--mono); }

  /* The headline: how the request travelled, with a bar down its edge in the tone of the whole. */
  .head { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--line); border-left: 3px solid var(--line); border-radius: var(--r-lg); background: var(--sunk); min-width: 0; }
  .head.ok { border-left-color: var(--ok); }
  .head.warn { border-left-color: var(--warn); }
  .head.bad { border-left-color: var(--fail); }
  .kind { flex: none; padding: 0 var(--sp-2); border-radius: var(--r-pill); background: var(--tint-sel); color: var(--accent); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .line { font-size: var(--fs-sm); overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }

  /* The story: a line down the left with a round node for each step, coloured by how it went. */
  .steps { list-style: none; margin: 0; padding: 0; position: relative; }
  .step { position: relative; display: grid; grid-template-columns: 24px 1fr auto; align-items: start; gap: var(--sp-2); padding: var(--sp-1-5) 0; }
  .step::before { content: ''; position: absolute; left: 11px; top: 0; bottom: 0; width: 2px; background: var(--line); }
  .step:first-child::before { top: 50%; }
  .step:last-child::before { bottom: 50%; }
  .step:only-child::before { display: none; }
  .node { position: relative; display: grid; place-items: center; width: 24px; height: 24px; border-radius: 50%; border: 1px solid var(--line); background: var(--panel); color: var(--muted); }
  .step.ok .node { color: var(--ok); border-color: var(--ok); background: var(--ok-t); }
  .step.warn .node { color: var(--warn); border-color: var(--warn); background: var(--warn-t); }
  .step.bad .node { color: var(--fail-text); border-color: var(--fail); background: var(--fail-t); }
  .step.info .node { color: var(--info); border-color: var(--info); background: var(--info-t); }
  .what { display: flex; flex-direction: column; min-width: 0; padding-top: 1px; }
  .title { font-weight: var(--fw-strong); font-size: var(--fs-md); }
  .detail { color: var(--muted); font: var(--fs-sm)/1.45 var(--mono); overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .took { font: var(--fs-sm) var(--mono); font-variant-numeric: tabular-nums; color: var(--muted); white-space: nowrap; padding-top: var(--sp-0-5); }
  .step.warn .took { color: var(--warn-text); }
  .step.bad .took { color: var(--fail-text); }

  /* The facts: cards that sit side by side while there is room. */
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: var(--sp-2); }
  .card { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--sunk); padding: var(--sp-2) var(--sp-3); min-width: 0; }
  h4 { display: flex; align-items: center; gap: var(--sp-2); margin: 0 0 var(--sp-1-5); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--line); }
  .card.ok .dot { background: var(--ok); }
  .card.warn .dot { background: var(--warn); }
  .card.bad .dot { background: var(--fail); }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-1) var(--sp-3); margin: 0; font-size: var(--fs-sm); }
  dt { color: var(--muted); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  dd.ok { color: var(--ok-text); }
  dd.warn { color: var(--warn-text); }
  dd.bad { color: var(--fail-text); }
  dd.info { color: var(--info-text); }
  .more { display: block; color: var(--muted); font-family: var(--mono); }

  /* The certificates: one card each, the server's first. */
  .chain { margin: var(--sp-1) 0 0; }
  .certs { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-2); }
  .cert { border: 1px solid var(--line); border-left: 3px solid var(--line); border-radius: var(--r-lg); background: var(--sunk); padding: var(--sp-2) var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  .cert.ok { border-left-color: var(--ok); }
  .cert.warn { border-left-color: var(--warn); }
  .cert.bad { border-left-color: var(--fail); }
  .top { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; }
  .role { padding: 0 var(--sp-2); border-radius: var(--r-pill); background: var(--info-t); color: var(--info-text); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .subject { font-family: var(--mono); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .expiry { margin-left: auto; font-size: var(--fs-sm); color: var(--ok-text); }
  .expiry.warn { color: var(--warn-text); }
  .expiry.bad { color: var(--fail-text); }
  .sub { display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .sub b { color: var(--text); font-weight: var(--fw-normal); }
  .names { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  .name { padding: 0 var(--sp-1-5); border: 1px solid var(--line); border-radius: var(--r-sm); font: var(--fs-sm) var(--mono); color: var(--muted); }

  .note { display: flex; gap: var(--sp-2); align-items: flex-start; margin: 0; color: var(--muted); font-size: var(--fs-sm); }
</style>
