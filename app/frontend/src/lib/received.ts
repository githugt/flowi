// A response never changes once it has been received: Go sends a new one. Deep $state would still wrap every object in
// it, down to each field of each row of a JSON body, and keep a signal for every field read.
// Before: one large response cost thousands of signals, and as many megabytes, on top of the data itself.
//
// Svelte makes only arrays and plain objects deeply reactive ("until it finds … an object created with Object.create"),
// so a prototype of its own leaves a response, and all it holds, as it is. Replacing the response still wakes its readers.
const RECEIVED: object = Object.create(Object.prototype)

/** A view that names a response by number instead of carrying it, because it was sent before. */
interface Naming {
  response?: { rev?: number } | null
  responseKept?: number
}

/**
 * Gives an update the response held for its request, in place of the one it left out. When that is not the one it
 * names, the older one stays on screen until `missingResponse` has been answered.
 */
export function keepResponse<V extends Naming>(next: V, held: V | undefined): V {
  if (next.responseKept) next.response = held?.response
  return next
}

/** Whether the view names a response that is not the one it holds: it has to be asked for. */
export function missingResponse(view: Naming | undefined): boolean {
  return !!view?.responseKept && view.response?.rev !== view.responseKept
}

/** A request view as it is to be held: its response is kept as plain data. */
export function holdingReceived<V extends { response?: unknown }>(view: V): V {
  if (view.response && typeof view.response === 'object') Object.setPrototypeOf(view.response, RECEIVED)
  return view
}
