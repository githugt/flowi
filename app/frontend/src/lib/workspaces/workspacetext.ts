// The words the workspace dialog and the sidebar's menu use for switching and removing a workspace.

/** What switching to a workspace does, said before it is done. */
export function switchNote(display: string): string {
  return `Flowi restarts to open ${display}. Flow changes that are not saved are kept as drafts and come back when you return to this workspace; environment changes that are not saved are lost, so save those first.`
}

/** What removing did, for the toast: the folder stayed, went to the trash, or was erased because the system has none. */
export function removalNote(display: string, files: boolean, trashed: boolean): string {
  if (!files) return `Removed ${display} from the list. Its folder is still on the disk.`
  return trashed ? `Removed ${display}. Its folder is in the trash.` : `Removed ${display}. The system has no trash, so its folder was erased.`
}
