// Which tabs have something still going on, for the pulsing dot on a tab: a connection that is open, or a flow that is
// running. A send in flight is not here (the send line shows that and it is over in moments), nor is a connection that
// is only being made or has ended: the dot says "live", and only live things loop.
import type { FlowView, LiveView } from './types'

export type TabLive = '' | 'live' | 'running'

export function tabLive(node: string, lives: Record<string, Pick<LiveView, 'state'> | undefined>, flows: Record<string, Pick<FlowView, 'run'> | undefined>): TabLive {
  if (flows[node]?.run?.running) return 'running'
  if (lives[node]?.state === 'open') return 'live'
  return ''
}

/** What a screen reader hears for the dot, after the tab's name. */
export function tabLiveWords(live: TabLive): string {
  return live === 'running' ? 'Running' : live === 'live' ? 'Connection open' : ''
}
