// Where an extracted or set value can be remembered for later sends and runs to read as {{name}}. The values live in
// memory while Flowi runs; they are never written to a file.

export interface KeepChoice {
  value: string
  label: string
  title: string
}

/** The places an extract row can keep its value, narrowest first. "" keeps it for the send that took it. */
export const extractKeeps: KeepChoice[] = [
  { value: '', label: 'This send only', title: 'The value is shown for this send and read by its hooks. Nothing else sees it.' },
  { value: 'request', label: 'Keep for this request', title: 'This request reads it again on its next sends, as {{name}}. Other requests do not see it.' },
  { value: 'collection', label: 'Keep for the collection', title: 'Every request and flow of this collection reads it as {{name}} until Flowi closes.' },
  { value: 'global', label: 'Keep globally', title: 'Everything in the workspace reads it as {{name}} until Flowi closes.' },
]

/** A set step has no request of its own, so it keeps for the collection or globally. */
export const setKeeps: KeepChoice[] = extractKeeps.filter((c) => c.value !== 'request')

/** What a scope is called in the saved-values list. */
export const scopeLabel = (scope: string): string => ({ request: 'this request', collection: 'collection', global: 'global' })[scope as 'request'] ?? scope

/** What the select on an extract row says about itself. */
export const extractKeepHelp = 'By default the value lives only in this send. Keeping it also lets later sends and flows read it as {{name}} until Flowi closes.'

/** What the select on a set value says about itself. */
export const setKeepHelp = 'By default the value lives in this run. Keeping it also lets later runs and requests read it as {{name}} until Flowi closes.'
