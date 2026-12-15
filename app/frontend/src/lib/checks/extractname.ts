// A flow reads an extracted value as {{ nodes.<step>.name }}. In an expression a hyphen is a minus sign, so
// {{ nodes.create.example-id }} asks for "nodes.create.example" minus "id" and fails with "undefined nodes.create.example"
// and "undefined id", although the value exists and the response pane shows it. The name is kept as written (it is valid
// in a file and as nodes.create["example-id"]), so the editor says so instead of refusing it.
// Before: a name like example-id was saved without a word and failed only when a later step read it.

/** A name that can follow a dot in an expression: letters, digits and _, not starting with a digit. */
const BARE = /^[\p{L}_][\p{L}\p{N}_]*$/u

/**
 * Says how to fix an extraction name that cannot follow a dot in {{ nodes.<step>.name }}; empty when it can, or when
 * there is no name yet (the row was just added).
 */
export function extractNameHint(name: string): string {
  const n = name.trim()
  if (n === '' || BARE.test(n)) return ''
  const safe = n.replace(/[^\p{L}\p{N}_]+/gu, '_').replace(/^(\p{N})/u, '_$1').replace(/^_+(?=\p{L})|_+$/gu, '')
  const reason = n.includes('-') ? 'the hyphen reads as a minus sign' : 'it is not a plain name'
  const fix = safe ? `Name it ${safe} to write {{ nodes.<step>.${safe} }}, or ` : ''
  return `In a flow, {{ nodes.<step>.${n} }} will not work: ${reason}. ${fix}write {{ nodes.<step>["${n}"] }}.`
}
