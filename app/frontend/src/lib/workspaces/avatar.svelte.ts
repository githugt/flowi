// The character chosen for the open workspace, which the sidebar draws, and a count that moves when any workspace's choice changes so the lists
// that show characters read them again. The choice itself lives in workspace.yaml (WorkspaceListService.SetAvatar); this only holds what was read.
import { WorkspaceListService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

/** What the picker is opened for: the workspace and the character it has now ('' for the automatic one). */
export interface PersonaAsk {
  /** The folder name, which names the workspace to the service. */
  name: string
  display: string
  /** What the automatic character is taken from. */
  seed: string
  avatar: string
}

class Avatars {
  /** The open workspace's chosen character; '' when it has none, so its folder name picks one. */
  open = $state('')
  /** Moves each time a choice is saved. */
  changes = $state(0)

  /** Reads the open workspace's choice. A list that cannot be read leaves what was there. */
  async load(): Promise<void> {
    try {
      this.open = ((await WorkspaceListService.List()) ?? []).find((w) => w.open)?.avatar ?? ''
    } catch {
      /* the sidebar keeps the automatic character */
    }
  }

  /** Saves a choice ('' for the automatic character) and reads the open one again. Rejects with the service's error. */
  async choose(name: string, avatar: string): Promise<void> {
    await WorkspaceListService.SetAvatar(name, avatar)
    this.changes++
    await this.load()
  }
}

export const avatars = new Avatars()
