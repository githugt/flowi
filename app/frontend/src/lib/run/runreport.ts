// "Copy for a bug report" for a saved run: written in Go from the saved run, with credentials masked as a request's
// report masks them, and said so in the note that follows the copy. The run dock and the flow's own failure panel both use it.
import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { bugReportNote } from '$lib/app/bugreportcopy'
import { copy } from '$lib/ui/clip'
import { errorText } from '$lib/app/errors'
import { ui } from '$lib/app/ui.svelte'

/** Copies the report of run `runId` of the flow `node`, read against `baselineId` (empty for none), named for the person by `baseLabel`. */
export async function copyRunReport(node: string, runId: string, baselineId: string, baseLabel: string): Promise<void> {
  try {
    const report = await FlowService.RunBugReport(node, runId, baselineId, baseLabel)
    await copy(report.text, 'for a bug report', bugReportNote(report.masked), false, { label: 'Show what was copied', run: () => (ui.copied = report.text) })
  } catch (e) {
    ui.toast(errorText(e), 'error')
  }
}
