// The values typed in the Run flow dialog: remembered for the next run of the same flow, and an input can be sent
// empty on purpose (a negative test such as "an empty email gives 422").
// Before: the dialog started blank each time, and an empty box was dropped, so an input could not be sent empty.

export interface LastInputs {
  values: Record<string, string>
  /** Inputs to send as the empty text, not leave unset. */
  empty: string[]
}

const last = new Map<string, LastInputs>()

/** What was used the last time this flow ran with inputs, or nothing. Only inputs the flow still has are kept. */
export function lastInputs(node: string, keys: string[]): LastInputs {
  const got = last.get(node)
  if (!got) return { values: {}, empty: [] }
  const has = new Set(keys)
  return {
    values: Object.fromEntries(Object.entries(got.values).filter(([k]) => has.has(k))),
    empty: got.empty.filter((k) => has.has(k)),
  }
}

export function rememberInputs(node: string, values: Record<string, string>, empty: string[]) {
  last.set(node, { values: { ...values }, empty: [...empty] })
}

/**
 * The inputs to hand to the run: each typed value, and an empty text for each input marked empty. A blank box that is
 * not marked is left out, so the flow's default applies. A marked input wins over what is typed in its box.
 */
export function inputsToSend(values: Record<string, string>, empty: string[]): Record<string, string> {
  const out = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== ''))
  for (const k of empty) out[k] = ''
  return out
}

/** The inputs a run cannot start without: the ones the flow gives no default. */
export function requiredKeys(inputs: { key: string; value: string }[]): string[] {
  return inputs.filter((i) => i.value === '').map((i) => i.key)
}

/** The required inputs that have nothing to send yet: a blank box that is not marked empty. */
export function missingInputs(required: string[], values: Record<string, string>, empty: string[]): string[] {
  return required.filter((k) => !(values[k] ?? '') && !empty.includes(k))
}

/**
 * What a plain Run sends without asking: the values last given for the required inputs, and which of them were sent
 * empty. Nothing is returned for an input that has none, so the caller can see that the dialog is still needed.
 * Before: any input without a default made the dialog open on every Run, however often the same values were typed.
 */
export function rememberedFor(required: string[], kept: LastInputs): LastInputs {
  return {
    values: Object.fromEntries(Object.entries(kept.values).filter(([k, v]) => required.includes(k) && v !== '')),
    empty: kept.empty.filter((k) => required.includes(k)),
  }
}
