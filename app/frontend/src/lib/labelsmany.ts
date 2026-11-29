// Tags and status for a set of marked rows: add or remove a tag on every one, or give them all a status.
// Before: the marked-rows bar offered only "Move to…", so a set was tagged one row at a time.
import { cleanTag, cleanTags } from './devstatus'

export interface LabelChange {
  /** Tags to add to every row (cleaned as the single-row form cleans them). */
  add: string[]
  /** Tags to take off every row that has them. */
  remove: string[]
  /** The status to give every row; undefined leaves each row's own, '' clears it. */
  status?: string
}

export interface Labelled {
  tags: string[]
  status: string
}

/** What a row's own tags and status become under the change. A row the change does not touch comes back as it was. */
export function applyLabelChange(row: Labelled, change: LabelChange): Labelled {
  const gone = new Set(change.remove.map(cleanTag))
  const tags = cleanTags([...row.tags.filter((t) => !gone.has(t)), ...change.add])
  return { tags, status: change.status ?? row.status }
}

/** Whether the change does anything at all (the dialog's Apply stays off until it does). */
export const changes = (c: LabelChange): boolean => cleanTags(c.add).length > 0 || cleanTags(c.remove).length > 0 || c.status !== undefined
