// What a right-click (or a drag) on a notebook of the sidebar can do: rename or move it, copy it, put it in the trash. The
// files are changed by Go; this keeps the window's tabs and drafts in step with the new name.
// Before: a notebook could be made and edited but not renamed, moved, copied or deleted.
import { NotebooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { errorText } from '$lib/app/errors'
import { notebookNode, validNotebookName, movedName, alreadyIn } from './notebooks'

/** Moves a notebook to a new name, and its tab with it. A tab with unsaved changes is not moved: they would be left under the old name. */
export async function relocateNotebook(scope: string, from: string, to: string): Promise<boolean> {
  const node = notebookNode(scope, from)
  if (app.isDirty(node)) {
    ui.toast('Save or discard the changes of this notebook first.', 'error')
    return false
  }
  try {
    await NotebooksService.Move(scope, from, to)
  } catch (e) {
    ui.toast(errorText(e), 'error')
    return false
  }
  if (app.tabs.some((t) => t.node === node)) {
    await app.close(node)
    app.openScreen(notebookNode(scope, to), to)
  }
  return true
}

/** Drops a notebook into a folder ("" for the top of its collection). */
export async function moveNotebookInto(scope: string, name: string, folder: string) {
  if (alreadyIn(name, folder)) return
  await relocateNotebook(scope, name, movedName(name, folder))
}

/** Asks for a new name, which may have a folder in front of it, and renames or moves the notebook to it. */
export function renameNotebook(scope: string, name: string) {
  ui.prompt({
    title: 'Rename or move notebook',
    label: 'Name (a folder in front, as guides/name, moves it there)',
    initial: name,
    done: async (text) => {
      const to = text.trim()
      if (to === name) return
      if (!validNotebookName(to)) throw new Error('A notebook is named with letters, digits, dots, dashes, underscores and spaces, and may sit in folders written folder/name.')
      if (!(await relocateNotebook(scope, name, to))) throw new Error('The notebook was not moved.')
    },
  })
}

/** Copies a notebook beside itself and opens the copy. */
export async function duplicateNotebook(scope: string, name: string) {
  try {
    const copied = await NotebooksService.Duplicate(scope, name)
    app.openScreen(notebookNode(scope, copied), copied)
  } catch (e) {
    ui.toast(errorText(e), 'error')
  }
}

/** Moves a notebook to the trash, after asking; the Trash screen puts it back. */
export function deleteNotebook(scope: string, name: string) {
  const node = notebookNode(scope, name)
  const unsaved = app.isDirty(node) ? ' Its unsaved changes are lost.' : ''
  ui.confirm(
    'Delete notebook',
    `${name} goes to the Trash, from where it can be put back.${unsaved}`,
    async () => {
      await app.close(node)
      await NotebooksService.Delete(scope, name)
      ui.toast(`Moved ${name} to the Trash.`, 'info', { action: { label: 'Open Trash', run: () => app.openScreen('screen:trash', 'Trash') } })
    },
    'Move to Trash',
    true,
  )
}
