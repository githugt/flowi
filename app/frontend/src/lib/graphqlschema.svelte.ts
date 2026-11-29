// The schema each GraphQL request's server gave when asked (Introspect schema): kept for the window's life, by the
// request's node, so the query box completes from it after a tab switch. It is not saved: a schema is the server's to
// change, and asking again is one click.
import { RequestService } from '../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { errorText } from './errors'
import type { GraphQLSchemaView } from './types'

interface Entry {
  schema: GraphQLSchemaView | null
  asking: boolean
  /** What went wrong the last time, "" when it went well. */
  problem: string
}

const entries = $state<Record<string, Entry>>({})
const blank: Entry = { schema: null, asking: false, problem: '' }

/** What is known of the schema of the request `node`. */
export function schemaState(node: string): Entry {
  return entries[node] ?? blank
}

/** How many types a person would call the schema's: the introspection types left out. */
export function typeCount(schema: GraphQLSchemaView): number {
  return Object.keys(schema.types).filter((n) => !n.startsWith('__')).length
}

/** Asks the request's server for its schema. A second ask while one is out does nothing. */
export async function introspect(node: string): Promise<void> {
  if (entries[node]?.asking) return
  entries[node] = { schema: entries[node]?.schema ?? null, asking: true, problem: '' }
  try {
    entries[node] = { schema: (await RequestService.IntrospectGraphQL(node)) as unknown as GraphQLSchemaView, asking: false, problem: '' }
  } catch (e) {
    entries[node] = { schema: entries[node]?.schema ?? null, asking: false, problem: errorText(e) }
  }
}
