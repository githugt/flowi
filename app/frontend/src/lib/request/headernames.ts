// Header names and values the editor suggests, and the headers Flowi adds itself, shown dimmed under the table.
// Before: nothing suggested a header, and Content-Type from the Body was invisible until the request went out.

export const COMMON_HEADERS = [
  'Accept', 'Accept-Language', 'Authorization', 'Cache-Control', 'Content-Type', 'Cookie', 'If-Match', 'If-None-Match',
  'If-Modified-Since', 'Idempotency-Key', 'Origin', 'Referer', 'User-Agent', 'X-Request-Id', 'X-Forwarded-For', 'X-API-Key',
]

/** Names offered in one click on an empty Headers section. Authorization is left out (Auth writes it), and Content-Type is kept: the body picks one for you, and this is how to choose another. */
export const STARTER_HEADERS = ['Accept', 'Content-Type', 'User-Agent', 'Cache-Control', 'X-Request-Id']

const CONTENT_TYPES = ['application/json', 'application/xml', 'application/x-www-form-urlencoded', 'multipart/form-data', 'text/plain', 'text/html', 'application/octet-stream']

const VALUES: Record<string, string[]> = {
  'content-type': CONTENT_TYPES,
  accept: ['application/json', 'application/xml', 'text/html', 'text/plain', '*/*'],
  'cache-control': ['no-cache', 'no-store', 'max-age=0'],
  'accept-language': ['en', 'en-US', 'de', 'fr'],
}

/** The values suggested for header `name` (any case); none for a free-text header. */
export function headerValues(name: string): string[] {
  return VALUES[name.trim().toLowerCase()] ?? []
}

export interface ImplicitHeader {
  name: string
  value: string
  /** Where it comes from: "from Body", "from Auth". */
  source: string
}

interface Shape {
  body: { JSON?: string; Text?: string; Form?: unknown[] | null; Multipart?: unknown[] | null; File?: string; GraphQL?: unknown }
  /** The request's method; a GraphQL body is a JSON body for any but GET, which sends it in the address. */
  method?: string
  /** The names of the headers the request sets, as typed. */
  headers: string[]
  /** An auth scheme is chosen. */
  hasAuth: boolean
  /** The GraphQL operation is a subscription: it opens a WebSocket, so the body's headers are not sent. */
  subscription?: boolean
}

/**
 * The headers Flowi adds that the request does not set itself: the Content-Type of the body (a Content-Type the
 * request sets wins, so none is listed then) and an Authorization header when an auth scheme is chosen.
 */
export function implicitHeaders(s: Shape): ImplicitHeader[] {
  const set = new Set(s.headers.map((h) => h.trim().toLowerCase()))
  const out: ImplicitHeader[] = []
  const b = s.body
  if (s.subscription) return out // a subscription is not an HTTP request with a body: the handshake carries the headers it names
  const graphql = !!b.GraphQL
  const type = graphql ? (s.method?.toUpperCase() === 'GET' ? '' : 'application/json') : b.JSON ? 'application/json' : b.Text ? 'text/plain; charset=utf-8' : b.Form?.length ? 'application/x-www-form-urlencoded' : b.Multipart?.length ? 'multipart/form-data' : ''
  if (type && !set.has('content-type')) out.push({ name: 'Content-Type', value: type, source: 'from Body' })
  if (graphql && !set.has('accept')) out.push({ name: 'Accept', value: 'application/graphql-response+json, application/json', source: 'from Body' })
  if (s.hasAuth && !set.has('authorization')) out.push({ name: 'Authorization', value: '…', source: 'from Auth' })
  return out
}
