// The menu of the connection picker: each connection with the address it stands for, then the way to the screen that edits them.
import type { MenuItem } from '../../components/ui/Menu.svelte'
import type { ConnectionChoice } from '$lib/app/types'

export function connectionItems(choices: ConnectionChoice[], pick: (name: string) => void, manage: () => void): MenuItem[] {
  const own = choices.filter((c) => c.where)
  const shared = choices.filter((c) => !c.where)
  const row = (c: ConnectionChoice, heading?: string): MenuItem => ({ label: c.name, detail: c.description ? `${c.url} · ${c.description}` : c.url, icon: 'globe', heading, onselect: () => pick(c.name) })
  const out: MenuItem[] = [
    ...own.map((c, i) => row(c, i === 0 ? own[0].where : undefined)),
    ...shared.map((c, i) => row(c, i === 0 && own.length ? 'Every collection' : undefined)),
  ]
  if (!out.length) out.push({ label: 'No connections yet', detail: 'Name an address once, and start requests with it', disabled: true, onselect: () => {} })
  out.push({ label: choices.length ? 'Manage connections…' : 'New connection…', icon: choices.length ? 'settings' : 'plus', separated: true, onselect: manage })
  return out
}
