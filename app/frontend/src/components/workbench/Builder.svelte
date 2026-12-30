<script lang="ts">
  // The choices of the guided builder, one line each: join, where, group by, show, sort. It changes a copy of the
  // question and reports it; the screen has Go write the SQL and run it.
  import { SHOWS, needsValue, opsFor, showColumns, type ColumnOption } from '$lib/collection/workbench'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import type { WorkbenchQuestion, WorkbenchTable } from '$lib/app/types'

  let {
    question,
    tables,
    columns,
    sortable,
    onchange,
    onunjoin,
  }: {
    question: WorkbenchQuestion
    tables: WorkbenchTable[]
    columns: ColumnOption[]
    /** The columns of the answer, to sort by. */
    sortable: string[]
    /** typing: a value is being typed, so the run can wait for a pause. */
    onchange: (next: WorkbenchQuestion, typing?: boolean) => void
    onunjoin: (table: string) => void
  } = $props()

  const at = <T,>(list: T[], i: number, item: T): T[] => list.map((v, k) => (k === i ? item : v))
  const without = <T,>(list: T[], i: number): T[] => list.filter((_, k) => k !== i)
  const kindOf = (ref: string) => columns.find((c) => c.value === ref)?.kind ?? 'text'
  const earlier = (table: string) => columns.filter((c) => tables.findIndex((t) => c.value.startsWith(t.name + '.')) < tables.findIndex((t) => t.name === table))
  const own = (table: string) => tables.find((t) => t.name === table)?.columns ?? []

  function addCondition() {
    const first = columns[0]
    if (first) onchange({ ...question, where: [...question.where, { column: first.value, op: opsFor(first.kind)[0].id, value: '' }] })
  }
  function setColumn(i: number, column: string) {
    const c = question.where[i]
    const ops = opsFor(kindOf(column))
    onchange({ ...question, where: at(question.where, i, { column, op: ops.some((o) => o.id === c.op) ? c.op : ops[0].id, value: kindOf(column) === kindOf(c.column) ? c.value : '' }) })
  }
  function addGroup() {
    const free = columns.find((c) => !question.groupBy.includes(c.value) && c.kind !== 'number') ?? columns.find((c) => !question.groupBy.includes(c.value))
    if (free) onchange({ ...question, groupBy: [...question.groupBy, free.value] })
  }
  function addShow() {
    // Beside a group a total is the likely thing; on its own, a column.
    const number = columns.find((c) => c.kind === 'number' && !/(^|[._])id$/i.test(c.value))
    const next = question.groupBy.length ? (number ? { func: 'sum', column: number.value } : { func: 'count', column: '' }) : { func: '', column: columns[0]?.value ?? '' }
    onchange({ ...question, show: [...question.show, next] })
  }
  function setFunc(i: number, func: string) {
    const fit = showColumns(func, columns)
    const column = func === 'count' ? '' : fit.some((c) => c.value === question.show[i].column) ? question.show[i].column : (fit[0]?.value ?? '')
    onchange({ ...question, show: at(question.show, i, { func, column }) })
  }
</script>

<div class="rows">
  {#each question.joins as j, i (j.table)}
    <div class="row" role="group" aria-label={`Join ${j.table}`}>
      <span class="key">Join</span>
      <div class="vals">
        <code>{j.table}</code>
        <span class="muted">where</span>
        <Select label={`Column of ${j.table} to match`} value={j.right} onchange={(e) => onchange({ ...question, joins: at(question.joins, i, { ...j, right: e.currentTarget.value }) })}>
          <option value="">choose a column</option>
          {#each own(j.table) as c (c)}<option value={c}>{c}</option>{/each}
        </Select>
        <span class="muted">equals</span>
        <Select label={`Column to join ${j.table} to`} value={j.left} onchange={(e) => onchange({ ...question, joins: at(question.joins, i, { ...j, left: e.currentTarget.value }) })}>
          <option value="">choose a column</option>
          {#each earlier(j.table) as c (c.value)}<option value={c.value}>{c.label}</option>{/each}
        </Select>
        <IconButton icon="close" size="xs" label={`Remove ${j.table}`} onclick={() => onunjoin(j.table)} />
      </div>
    </div>
    {#if !j.left || !j.right}<p class="hint">Choose the two columns to match, or {j.table} is left out.</p>{/if}
  {/each}

  <div class="row" role="group" aria-label="Where">
    <span class="key">Where</span>
    <div class="stack">
      {#each question.where as c, i (i)}
        <div class="vals">
          <Select label="Column to test" value={c.column} onchange={(e) => setColumn(i, e.currentTarget.value)}>
            {#each columns as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </Select>
          <Select label="Test" value={c.op} onchange={(e) => onchange({ ...question, where: at(question.where, i, { ...c, op: e.currentTarget.value }) })}>
            {#each opsFor(kindOf(c.column)) as o (o.id)}<option value={o.id}>{o.label}</option>{/each}
          </Select>
          {#if needsValue(c.op)}
            {#if kindOf(c.column) === 'bool'}
              <Select label="Value" value={c.value} onchange={(e) => onchange({ ...question, where: at(question.where, i, { ...c, value: e.currentTarget.value }) })}>
                <option value="">choose</option><option value="true">true</option><option value="false">false</option>
              </Select>
            {:else}
              <TextInput mono label="Value" placeholder="value" inputmode={kindOf(c.column) === 'number' ? 'decimal' : undefined} style="width: 14em"
                bind:value={() => c.value, (v) => onchange({ ...question, where: at(question.where, i, { ...c, value: v }) }, true)} />
            {/if}
          {/if}
          <IconButton icon="close" size="xs" label="Remove this condition" onclick={() => onchange({ ...question, where: without(question.where, i) })} />
        </div>
      {/each}
      <div><Button variant="link" onclick={addCondition}>+ {question.where.length ? 'and' : 'condition'}</Button></div>
    </div>
  </div>

  <div class="row" role="group" aria-label="Group by">
    <span class="key">Group by</span>
    <div class="vals">
      {#each question.groupBy as g, i (i)}
        <span class="pair">
          <Select label="Column to group by" value={g} onchange={(e) => onchange({ ...question, groupBy: at(question.groupBy, i, e.currentTarget.value) })}>
            {#each columns as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
          </Select>
          <IconButton icon="close" size="xs" label="Stop grouping by this" onclick={() => onchange({ ...question, groupBy: without(question.groupBy, i) })} />
        </span>
      {/each}
      <Button variant="link" onclick={addGroup}>+ group</Button>
    </div>
  </div>

  <div class="row" role="group" aria-label="Show">
    <span class="key">Show</span>
    <div class="stack">
      {#each question.show as s, i (i)}
        <div class="vals">
          <Select label="How to show it" value={s.func} onchange={(e) => setFunc(i, e.currentTarget.value)}>
            {#each SHOWS as f (f.id)}<option value={f.id}>{f.label}</option>{/each}
          </Select>
          {#if s.func !== 'count'}
            <Select label="Column to show" value={s.column} onchange={(e) => onchange({ ...question, show: at(question.show, i, { ...s, column: e.currentTarget.value }) })}>
              {#each showColumns(s.func, columns) as o (o.value)}<option value={o.value}>{o.label}</option>{/each}
            </Select>
          {/if}
          <IconButton icon="close" size="xs" label="Remove this column" onclick={() => onchange({ ...question, show: without(question.show, i) })} />
        </div>
      {/each}
      <div class="vals">
        {#if !question.show.length}<span class="muted">{question.groupBy.length ? 'the group and how many rows it has' : 'every column'}</span>{/if}
        <Button variant="link" onclick={addShow}>+ column or total</Button>
      </div>
    </div>
  </div>

  <div class="row" role="group" aria-label="Sort">
    <span class="key">Sort by</span>
    <div class="vals">
      <Select label="Column to sort by" value={question.sortBy} onchange={(e) => onchange({ ...question, sortBy: e.currentTarget.value })}>
        <option value="">{question.groupBy.length ? 'the first total, largest first' : 'as received'}</option>
        {#each sortable as c, i (i)}<option value={c}>{c}</option>{/each}
      </Select>
      {#if question.sortBy}
        <Select label="Direction" value={question.descending ? 'down' : 'up'} onchange={(e) => onchange({ ...question, descending: e.currentTarget.value === 'down' })}>
          <option value="up">smallest first</option><option value="down">largest first</option>
        </Select>
      {/if}
    </div>
  </div>
</div>

<style>
  .rows { display: flex; flex-direction: column; gap: var(--sp-2); }
  .row { display: grid; grid-template-columns: 6em minmax(0, 1fr); gap: var(--sp-2); align-items: start; }
  .key { color: var(--muted); font-size: var(--fs-sm); line-height: var(--ctl-h); }
  .stack { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .vals { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); min-height: var(--ctl-h); }
  .pair { display: inline-flex; align-items: center; gap: var(--sp-0-5); }
  .muted, .hint { color: var(--muted); font-size: var(--fs-sm); }
  .hint { margin: 0 0 0 6.5em; }
  code { font: var(--fs-sm) var(--mono); }
</style>
