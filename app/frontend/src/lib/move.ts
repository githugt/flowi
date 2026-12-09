// Moving requests to another collection or folder, from the Move dialog, a drag onto a tree row,
// or the selection bar. Their tabs close first, since the move gives them new rows. A move takes each
// request's edit slot along, so open edits are stored in it first rather than refusing to move a
// request with unsaved changes (a draft that was never saved always has some).
import { RequestService, WorkspaceService } from '../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { app } from './app.svelte'
import { ui } from './ui.svelte'
import { tabsAffected } from './menus'

/**
 * Moves the request rows into a collection or request-folder row. A request that leaves its collection is left unfound
 * by the flow steps that run it, so they are named first and the move waits for "Move anyway".
 * Before: nothing was asked and the flows then showed "unknown request".
 */
export async function moveRequests(ids: string[], into: string) {
  await askThenMove(ids, into, (i, row) => WorkspaceService.MoveInto(i, row))
}

/** Keeps drafts in a collection or request-folder row: as a move, and Go also saves each and names it by its address. */
export async function saveDrafts(ids: string[], into: string) {
  await askThenMove(ids, into, (i, row) => WorkspaceService.SaveDrafts(i, row))
}

type Mover = (ids: string[], into: string) => Promise<unknown>

async function askThenMove(ids: string[], into: string, move: Mover) {
  const q = (await WorkspaceService.MoveQuestion(ids, into)) as unknown as { text: string; title: string; action: string }
  if (q.text) ui.confirm(q.title || 'Move', q.text, () => void moveNow(ids, into, move), q.action || 'Move')
  else await moveNow(ids, into, move)
}

async function moveNow(ids: string[], into: string, move: Mover) {
  const tabs = await tabsAffected(ids)
  if (!(await RequestService.Keep(tabs))) {
    ui.toast('A request has changes only Save can keep (a new version or default). Save it, then move it.', 'error')
    return
  }
  await app.closeAll(tabs)
  app.marked = []
  await move(ids, into)
}

/** The rows a drag of `id` takes: every marked row when id is one of them, else id alone. Rows that are
 *  not requests stay where they are (the bridge skips them). */
export function movingWith(id: string): string[] {
  return app.marked.includes(id) ? [...app.marked] : [id]
}
