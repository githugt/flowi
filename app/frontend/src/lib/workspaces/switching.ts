import { WorkspaceListService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { ui } from '$lib/app/ui.svelte'
import { errorText } from '$lib/app/errors'
import { switchNote } from './workspacetext'

/** Asks before switching, then switches: Flowi restarts into the workspace, so the question says what happens to unsaved work. */
export function confirmSwitch(w: { name: string; display: string }, lead = '') {
  ui.confirm(
    `Switch to ${w.display}?`,
    `${lead} ${switchNote(w.display)}`.trim(),
    () => void WorkspaceListService.Switch(w.name).catch((e) => ui.toast(errorText(e), 'error')),
    'Switch and restart',
  )
}

/** Asks for a name and makes the workspace, then offers to switch to it. A refusal (a name that is taken) brings the question back with the words and the text typed. */
export function newWorkspace(after: () => void | Promise<unknown> = () => {}) {
  ui.prompt({
    title: 'New workspace',
    label: 'Name',
    initial: '',
    done: async (name) => {
      const made = await WorkspaceListService.Create(name)
      await after()
      confirmSwitch(made, `Made ${made.display}.`)
    },
  })
}
