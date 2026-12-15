// "Try the example": opens the small collection that comes with a demo server of its own, and chooses its environment
// so its flows run at once. The same action from the Collections screen, the Home and Welcome pages and the empty sidebar.
// Before: only the Collections screen offered it, three screens down from where a first run starts.
import { ManagerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { app } from '$lib/app/app.svelte'
import { reported } from '$lib/app/reported'
import { ui } from '$lib/app/ui.svelte'

/** The example's environment holds the address of the demo server the app started for it (lib/example_api.go). */
export const EXAMPLE_ENVIRONMENT = 'demo'

/** Opens the example and chooses its environment. True when it opened. */
export async function tryExample(): Promise<boolean> {
  if (!(await reported(ManagerService.OpenExample(), ui.toast, 'Example opened'))) return false
  await app.selectEnvironment(EXAMPLE_ENVIRONMENT)
  return true
}

/** Whether the workspace holds a collection the person made or mounted (Drafts does not count). */
export const hasCollections = (roots: { kind: string; scratch?: boolean }[] | undefined): boolean => !!roots?.some((n) => n.kind === 'collection' && !n.scratch)
