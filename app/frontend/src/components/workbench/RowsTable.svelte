<script lang="ts">
  // The rows of an answer: numbers with a small bar beside them, a standing in its colour, and headings that can be
  // pressed where there is something to do with a column.
  import { isNull, nestedCell, numberColumns, standingTone } from '$lib/collection/workbench'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'

  let {
    columns,
    rows,
    onhead,
  }: {
    columns: string[]
    rows: string[][]
    /** Pressing a column's heading; without it the headings are words. */
    onhead?: (column: string, numeric: boolean, at: { x: number; y: number }) => void
  } = $props()

  const numbers = $derived(numberColumns(rows, columns.length))
  // A bar says how large a figure is, which for a column that names things says nothing.
  const barred = (c: number) => numbers[c] && !/(^|_)id$/i.test(columns[c] ?? '')
  function press(e: MouseEvent, column: string, c: number) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    onhead?.(column, numbers[c] !== null, { x: r.left, y: r.bottom })
  }
</script>

{#snippet value(cell: string, c: number)}
  {@const tone = standingTone(columns[c] ?? '', cell)}
  {@const nested = nestedCell(cell)}
  {#if tone}<Pill {tone}>{cell}</Pill>
  {:else if nested}<span class="nested" title={cell}>{nested}</span>
  {:else if cell === 'true' || cell === 'false'}<Pill tone={cell === 'true' ? 'var(--c-green)' : 'var(--muted)'}>{cell}</Pill>
  {:else}{isNull(cell) ? '' : cell}{/if}
{/snippet}

<div class="scroll">
  {#if rows.length === 1 && columns.length > 1 && !onhead}
    <!-- One record reads better down the page than across it. -->
    <table class="matrix record">
      <thead><tr><th scope="col">Field</th><th scope="col">Value</th></tr></thead>
      <tbody>
        {#each columns as col, c (c)}
          <tr><th scope="row">{col}</th><td class:null={isNull(rows[0]![c]!)} class:num={numbers[c] !== null} title={rows[0]![c]}>{@render value(rows[0]![c]!, c)}</td></tr>
        {/each}
      </tbody>
    </table>
  {:else}
  <table class="matrix">
    <!-- By position: a written join can give two columns one name. -->
    <thead>
      <tr>
        {#each columns as col, c (c)}
          <th scope="col">
            {#if onhead}
              <button type="button" class="colh" onclick={(e) => press(e, col, c)}><span class="glyph" aria-hidden="true">{numbers[c] === null ? 'Aa' : '#'}</span> {col} <Icon name="chevd" size="xs" /></button>
            {:else}{col}{/if}
          </th>
        {/each}
      </tr>
    </thead>
    <tbody>
      {#each rows as row, r (r)}
        <tr>
          {#each row as cell, c (c)}
            <td class:null={isNull(cell)} class:num={numbers[c] !== null} title={cell.length > 40 ? cell : undefined}>
              {@render value(cell, c)}
              {#if barred(c) && !isNull(cell)}<i class="inbar" aria-hidden="true" style:width="{(Math.abs(Number(cell)) / numbers[c]!) * 70}px"></i>{/if}
            </td>
          {/each}
        </tr>
      {/each}
    </tbody>
  </table>
  {/if}
</div>

<style>
  .scroll { overflow: auto; max-height: 55vh; }
  .nested { color: var(--c-purple); background: color-mix(in srgb, var(--c-purple) 14%, transparent); border-radius: var(--r-sm); padding: 0 var(--sp-1-5); font-family: var(--font); font-size: var(--fs-sm); }
  .record th[scope='row'] { position: static; text-transform: none; letter-spacing: normal; font-size: var(--fs-sm); color: var(--muted); border-bottom: 1px solid var(--line); text-align: left; width: 30%; }
  .record tbody tr:last-child th[scope='row'] { border-bottom: 0; }
  td.num { color: var(--c-blue); }
  th { position: sticky; top: 0; background: var(--panel); white-space: nowrap; }
  td { white-space: nowrap; max-width: 28em; overflow: hidden; text-overflow: ellipsis; font-family: var(--mono); }
  td.null::after { content: 'null'; color: var(--muted); font-style: italic; }
  .colh { background: none; border: 0; padding: 0; margin: 0; color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; cursor: pointer; display: inline-flex; gap: var(--sp-1); align-items: center; }
</style>
