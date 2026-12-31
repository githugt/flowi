// The state behind Activity, shared by the list in the footer's popover and the same list kept open as a panel: what is
// going on (each row dated by when this window first saw it), what finished since, the stop calls, and the clock that
// ticks the seconds while either of them is showing. Made once, in the footer, which hands it to both.
// Before: the list's state lived in the chip, so the list could be shown only in the popover.
import { untrack } from 'svelte'
import { FlowService, RecorderService, ReplayerService, RequestService, SchedulesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { activityChip, finishedSince, keepFinished, stampSince, type ActivityItem, type ActivityStop, type FinishedItem } from './activity'
import { elapsedText } from '$lib/format/elapsed'

const CALLS: Record<ActivityStop, (node: string) => Promise<unknown>> = {
  disconnect: (node) => RequestService.LiveDisconnect(node),
  'cancel-flow': (node) => FlowService.Cancel(node),
  'cancel-send': (node) => RequestService.Cancel(node),
  'stop-replayer': () => ReplayerService.Stop(),
  'stop-recorder': () => RecorderService.Stop(),
  'stop-schedules': () => SchedulesService.StopRunner(),
}

export const STOP_WORDS: Record<ActivityStop, string> = { disconnect: 'Disconnect', 'cancel-flow': 'Cancel', 'cancel-send': 'Cancel', 'stop-replayer': 'Stop', 'stop-recorder': 'Stop', 'stop-schedules': 'Stop' }

const KIND_WORD: Record<string, string> = { flow: 'Flow', send: 'Request', connection: 'Connection', stream: 'Stream', service: 'Service' }

/** Must run while a component is being made (it sets up effects): the footer, or the chip when it is used alone. */
export function createActivityHub(listed: () => ActivityItem[]) {
  const seen = new Map<string, number>()
  const items = $derived(stampSince(listed(), seen, Date.now()))
  const chip = $derived(activityChip(items))

  // The messages of a list the person is looking at are read: its tab is in front. The call clears Go's count, which comes
  // back as the next view, so this runs once for the messages that arrived, not again for each.
  $effect(() => {
    for (const i of items) if (i.pausable && i.unread && i.node === app.active) void RequestService.LiveRead(i.node).catch(ui.fail)
  })

  // What went away since the last look is kept, newest first, for the "Finished lately" part. `before` is only what the last look saw.
  let finished = $state<FinishedItem[]>([])
  let before: ActivityItem[] = []
  const how = (i: ActivityItem) => (i.kind === 'flow' ? (app.flows[i.node]?.run.error || app.flows[i.node]?.run.summary || '') : '')
  // How a row came out, for the colour of its bar in the Activity card: a flow by its run, a send by its response.
  const okOf = (i: ActivityItem): boolean | null => {
    if (i.kind === 'flow') {
      const r = app.flows[i.node]?.run
      return r ? !r.failed && !r.error : null
    }
    if (i.kind === 'send') {
      const v = app.requests[i.node]
      return v ? !v.sendError && v.response?.status === 'passed' : null
    }
    return null
  }
  $effect(() => {
    const now = items
    const gone = finishedSince(before, now, Date.now(), how, okOf)
    before = now
    if (gone.length) finished = keepFinished(untrack(() => finished), gone)
  })

  // The seconds tick only while a list is showing: nothing runs for a panel nobody is looking at.
  const watchers = $state(new Set<string>())
  const watching = $derived(watchers.size > 0)
  let now = $state(Date.now())
  $effect(() => {
    if (!watching) return
    now = Date.now()
    const timer = setInterval(() => (now = Date.now()), 1000)
    return () => clearInterval(timer)
  })

  // A stop was asked for and the row is still there: its button waits instead of being pressed twice.
  let stopping = $state<string[]>([])

  return {
    get items() { return items },
    get chip() { return chip },
    get finished() { return finished },
    get now() { return now },
    get stopping() { return stopping },
    /** The list is showing (`who` is the popover or the panel): the clock runs while any is. */
    watch(who: string, on: boolean) {
      if (on) watchers.add(who)
      else watchers.delete(who)
    },
    clear() { finished = [] },
    stop(item: ActivityItem) {
      stopping = [...stopping, item.id]
      CALLS[item.stop](item.node).catch((e) => {
        stopping = stopping.filter((id) => id !== item.id)
        ui.fail(e)
      })
    },
    // Pause list holds the list of messages still while the connection goes on; what arrives waits and shows on resume.
    togglePause(item: ActivityItem) {
      const call = item.paused ? RequestService.LiveResume : RequestService.LivePause
      call(item.node).catch(ui.fail)
    },
    // A tab that is open comes to the front; a screen (the replayer, the schedules) is opened; a document whose tab was
    // closed is opened again. Nothing else can be reached.
    reachable: (node: string) => app.tabs.some((t) => t.node === node) || node.startsWith('screen:') || !!app.find(node),
    go(node: string, name: string) {
      if (app.tabs.some((t) => t.node === node)) app.active = node
      else if (node.startsWith('screen:')) app.openScreen(node, name)
      else {
        const n = app.find(node)
        if (n) void app.open(n)
      }
    },
    elapsed: (since: number | undefined) => elapsedText(now - (since ?? now)),
    finishedNote(f: FinishedItem) {
      const ended = now - f.endedAt < 5000 ? 'just now' : `ended ${elapsedText(now - f.endedAt)} ago`
      return [ended, f.took >= 500 ? `took ${elapsedText(f.took)}` : '', f.note].filter(Boolean).join(' · ')
    },
    kindWord: (kind: string) => KIND_WORD[kind] ?? '',
  }
}

export type ActivityHub = ReturnType<typeof createActivityHub>
