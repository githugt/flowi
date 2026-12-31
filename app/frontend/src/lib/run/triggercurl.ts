// The curl line that starts a flow or a notebook through the HTTP trigger: the route is POST /flows/<flow>/run (or
// /notebooks/<name>/run) and
// the token goes in an Authorization header as a bearer token.
// Before: the screen gave a bare token and the route in a sentence; the user had to write the line.

const quote = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`

/**
 * `addr` is where the server listens ("127.0.0.1:8081"); `name` the flow's or notebook's; `token` the trigger token.
 * `collection` is given when another collection has one of the same name.
 */
export function triggerCurl(addr: string, name: string, token: string, kind: 'flows' | 'notebooks' = 'flows', collection = ''): string {
  const host = addr.trim() || '127.0.0.1:8081'
  const base = /^https?:\/\//.test(host) ? host : `http://${host}`
  const query = collection ? `?collection=${encodeURIComponent(collection)}` : ''
  const url = `${base.replace(/\/$/, '')}/${kind}/${encodeURIComponent(name || '<flow>')}/run${query}`
  return `curl -X POST -H ${quote('Authorization: Bearer ' + token)} ${quote(url)}`
}
