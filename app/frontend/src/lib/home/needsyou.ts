// What the buttons of the Home page's "Needs you" and of the Schedules rows do in the window.
import { app } from '$lib/app/app.svelte'
import { errorText } from '$lib/app/errors'
import { runNeedsConfirm, writesQuestion, writesUnknownQuestion } from '$lib/request/protect'
import { openRunPanel } from '$lib/run/runpanels.svelte'
import { ui } from '$lib/app/ui.svelte'
import { FlowService, SchedulesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

/**
 * Opens the flow a run belongs to and puts that run in the run inspector under its canvas, read against the last run that
 * passed. False, with a notice, when the flow is no longer in the workspace.
 */
export async function openRunInInspector(node: string, run: string): Promise<boolean> {
  const n = node ? app.find(node) : undefined
  if (!n) {
    ui.toast('That flow is no longer in the workspace, so its run cannot be opened.')
    return false
  }
  openRunPanel(n.id, 'inspector', run)
  await app.open(n)
  return true
}

/**
 * Runs a schedule's flow now, in the schedule's environment and with its inputs (Go's SchedulesService.RunNow, which is
 * the Run button's path), and opens the flow so the run shows there as it goes. A protected environment asks first, as the
 * Run button does, and lists the steps that change data. A schedule's notebook runs in the background and is not
 * opened: its row says how it went.
 */
export async function runScheduleNow(s: { name: string; env: string; node: string; notebook?: string }): Promise<void> {
  if (s.notebook) {
    if (!runNeedsConfirm(s.env, app.tree?.protected ?? [])) return start(s.name)
    return ui.confirm(`Run ${s.name} in ${s.env}?`, `${s.env} is protected. The blocks of ${s.notebook} run there and may change data.`, () => void start(s.name), 'Run now')
  }
  const flow = s.node ? app.find(s.node) : undefined
  if (!flow) return void ui.toast(`The flow of ${s.name} is not in the workspace, so it cannot run.`)
  if (runNeedsConfirm(s.env, app.tree?.protected ?? [])) {
    // The steps that change data are read from the open flow.
    await app.open(flow, false)
    let text = ''
    try {
      const lines = (await FlowService.Writes(flow.id)) ?? []
      if (lines.length) text = writesQuestion(s.env, lines)
    } catch {
      text = writesUnknownQuestion(s.env)
    }
    if (text) return ui.confirm(`Run ${s.name} in ${s.env}?`, text, () => void start(s.name), 'Run now')
  }
  await start(s.name)
}

async function start(name: string) {
  try {
    const node = await SchedulesService.RunNow(name)
    const flow = app.find(node)
    if (flow) await app.open(flow)
  } catch (e) {
    ui.toast(errorText(e), 'error')
  }
}

export { keepDismissedNeeds, readDismissedNeeds } from './needsdismissed'
