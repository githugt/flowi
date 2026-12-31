// What the Connections screen does with a connection that is not drawing: its form, and the list written back.
import type { NamedConnection } from '$lib/app/types'

/** What the form of one connection holds until Save. */
export interface ConnectionDraft {
  description: string
  url: string
  auth: string
}

export const connectionDraft = (c: NamedConnection): ConnectionDraft => ({ description: c.description, url: c.url, auth: c.auth })

/** A row for a connection just named: the name and the address, the rest to fill in. */
export const newRow = (name: string, url: string): NamedConnection => ({ name: name.trim(), description: '', url: url.trim(), auth: '', uses: [], kind: '', protocol: '' })

/** The connection as the form leaves it: the name stays (requests note it by that name). */
export const draftToRow = (c: NamedConnection, d: ConnectionDraft): NamedConnection => ({
  name: c.name,
  description: d.description,
  url: d.url.trim(),
  auth: d.auth,
  uses: c.uses,
  kind: c.kind,
  protocol: c.protocol,
})

/** Whether the form differs from what is stored. */
export function draftChanged(c: NamedConnection, d: ConnectionDraft): boolean {
  const was = draftToRow(c, connectionDraft(c))
  const now = draftToRow(c, d)
  return was.description !== now.description || was.url !== now.url || was.auth !== now.auth
}

/** The list with `row` in the place of the connection called `name`. */
export const withRow = (rows: NamedConnection[], name: string, row: NamedConnection): NamedConnection[] => rows.map((r) => (r.name === name ? row : r))

export const withoutRow = (rows: NamedConnection[], name: string): NamedConnection[] => rows.filter((r) => r.name !== name)
