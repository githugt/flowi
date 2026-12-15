import { RequestService, SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { bodyPaths, DEFAULT_PATHS, type Item, type PathOptions } from './exprcomplete'
import type { ResponseView } from '$lib/app/types'

const source = 'from the last response'

function parse(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    return undefined // not JSON: no fields to offer
  }
}

/**
 * The body fields known from what the request last returned: the parsed body of an HTTP response,
 * or the JSON of the first message received. They are the paths a check or a filter can read.
 */
export function responsePaths(response: ResponseView | null | undefined, kind: string, asMessages: boolean, paths: Readonly<PathOptions> = DEFAULT_PATHS): Item[] {
  if (!response) return []
  if (kind === 'http') return bodyPaths(response.bodyJson, 'body', source, paths)
  if (kind === 'dataset') return datasetPaths(response)
  const first = response.messages?.find((m) => m.direction !== 'sent') ?? response.messages?.[0]
  const body = first && parse(first.body)
  if (body === undefined || body === null) return []
  return asMessages ? [...bodyPaths(body, 'body', source, paths), ...bodyPaths(body, 'messages[0].body', source, paths)] : bodyPaths(body, 'body', source, paths)
}

/** A dataset's columns, read from the first row the way a check reads them: rows[0].name. */
function datasetPaths(response: ResponseView): Item[] {
  return (response.table?.columns ?? []).map((name) => ({ insert: `rows[0]${/^[A-Za-z_]\w*$/.test(name) ? '.' + name : `[${JSON.stringify(name)}]`}`, detail: source }))
}

/** The first entry of each name: the live response says more than the saved one, so it goes first. */
export function unique(items: Item[]): Item[] {
  const seen = new Set<string>()
  return items.filter((i) => !seen.has(i.insert) && !!seen.add(i.insert))
}

const sentSource = 'from the request body'

/**
 * A request body written as JSON, read as far as its shape goes. A {{placeholder}} stands for a value the send fills
 * in, so it is read as 0: a string stays a string, and a bare one becomes a number. Undefined when it is not JSON.
 */
export function requestJson(text: string | undefined): unknown {
  const body = text?.trim()
  if (!body || (body[0] !== '{' && body[0] !== '[')) return undefined
  return parse(body.replace(/\{\{[^}]*\}\}/g, '0'))
}

/**
 * What an HTTP check can read beyond body and status: the response as a whole (response.status, response.body.id) and
 * the request (request.method, request.json.name, from the body written in the editor).
 */
export function httpMembers(response: ResponseView | null | undefined, requestBody: string | undefined, paths: Readonly<PathOptions> = DEFAULT_PATHS): Item[] {
  const sent = requestJson(requestBody)
  const out: Item[] = [
    { insert: 'response.status', detail: 'the HTTP status' },
    { insert: 'response.headers', detail: 'response headers, lower case' },
    { insert: 'response.text', detail: 'the body as text' },
    { insert: 'response.time', detail: 'how long the send took' },
    { insert: 'response.cookies', detail: 'cookies the response set' },
    ...(response ? bodyPaths(response.bodyJson, 'response.body', source, paths) : [{ insert: 'response.body', detail: 'the response body' }]),
    { insert: 'headers["content-type"]', detail: 'a response header' },
    { insert: 'request.method', detail: 'what was sent' },
    { insert: 'request.url', detail: 'what was sent' },
    { insert: 'request.headers', detail: 'what was sent' },
    { insert: 'request.body', detail: 'the request body as text' },
    { insert: 'request.json', detail: 'a JSON request body, field by field' },
  ]
  if (sent !== undefined && sent !== null) out.push(...bodyPaths(sent, 'request.json', sentSource, paths).slice(1)) // request.json is listed above
  return out
}

/**
 * What a check or filter on a request can name: the body fields of its last response, the
 * environment and its own variables, the fields it is known to return (schema, examples, last saved response), then the roots, functions and keywords of the context.
 */
export function requestVocabulary(context: string, node: string, response: ResponseView | null | undefined, kind: string, requestBody?: string) {
  return async (): Promise<Item[]> => {
    const [roots, names] = await Promise.all([SystemService.ExpressionVocabulary(context), RequestService.ExpressionNames(node)])
    const members = context === 'request.check' && kind === 'http' ? httpMembers(response, requestBody) : []
    return unique([...responsePaths(response, kind, context !== 'message.filter'), ...members, ...(names as Item[]), ...(roots as Item[])])
  }
}
