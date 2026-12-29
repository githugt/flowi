// The text of each open notebook as the person is changing it, and the text last saved. Every change to a notebook (a
// value in a block's form, a block added or removed, a word typed in the text view) changes this draft and nothing else;
// the file is written only by Save. So the tab can say "unsaved", Undo can step back, and Discard can go back to the file.
// Before: a block added with + Add block, or a form value, was written to the file at once, so there was nothing to undo
// and the tab never showed that the page had changed.
import { NotebooksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { notebookOf } from './notebooks'

interface Draft {
  /** The text in the file. */
  saved: string
  /** The text now. */
  text: string
  undo: string[]
  redo: string[]
  /** The kind of the last change: a run of changes of one kind (typing in a field) is one step back. */
  key: string
}

/** How many steps back are kept. */
const DEPTH = 100

class NotebookDrafts {
  #all = $state<Record<string, Draft>>({})

  has(node: string): boolean {
    return node in this.#all
  }

  /** The text now, or "" for a notebook that has no draft yet. */
  text(node: string): string {
    return this.#all[node]?.text ?? ''
  }

  isDirty(node: string): boolean {
    const d = this.#all[node]
    return !!d && d.text !== d.saved
  }

  canUndo(node: string): boolean {
    return (this.#all[node]?.undo.length ?? 0) > 0
  }

  canRedo(node: string): boolean {
    return (this.#all[node]?.redo.length ?? 0) > 0
  }

  /** Starts a draft from the file's text. One that already has changes is kept as it is; a clean one follows the file. */
  begin(node: string, fileText: string) {
    const d = this.#all[node]
    if (d && d.text !== d.saved) return
    this.#all[node] = { saved: fileText, text: fileText, undo: d?.undo ?? [], redo: [], key: '' }
  }

  /**
   * Makes `text` the draft. `key` names the kind of change: changes of one kind in a row (typing) are one step for Undo;
   * no key makes a step of its own.
   */
  set(node: string, text: string, key = '') {
    const d = this.#all[node]
    if (!d || d.text === text) return
    if (!key || key !== d.key) d.undo = [...d.undo, d.text].slice(-DEPTH)
    d.key = key
    d.redo = []
    d.text = text
  }

  undo(node: string) {
    const d = this.#all[node]
    if (!d?.undo.length) return
    d.redo = [...d.redo, d.text]
    d.text = d.undo[d.undo.length - 1]
    d.undo = d.undo.slice(0, -1)
    d.key = ''
  }

  redo(node: string) {
    const d = this.#all[node]
    if (!d?.redo.length) return
    d.undo = [...d.undo, d.text]
    d.text = d.redo[d.redo.length - 1]
    d.redo = d.redo.slice(0, -1)
    d.key = ''
  }

  /** Goes back to the saved text; a step of its own, so Undo brings the changes back. */
  discard(node: string) {
    const d = this.#all[node]
    if (d) this.set(node, d.saved)
  }

  /** Writes the draft to the file. Rejects with the reason when it cannot. */
  async save(node: string) {
    const id = notebookOf(node)
    const d = this.#all[node]
    if (!id || !d || d.text === d.saved) return
    const text = d.text
    await NotebooksService.SaveText(id.scope, id.name, text)
    d.saved = text
  }

  /** The file now holds `text` (a run that kept its results wrote it): the draft is that text and clean. */
  saved(node: string, text: string) {
    const d = this.#all[node]
    if (!d) return
    if (d.text !== text) this.set(node, text)
    d.saved = text
  }

  /** Forgets a notebook's draft: its tab closed. */
  forget(node: string) {
    delete this.#all[node]
  }
}

export const notebookDrafts = new NotebookDrafts()
