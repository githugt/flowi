/** The drivers that read data files (a file or a folder of them) rather than connect to a database server. */
export const FILE_DRIVERS = ['csv', 'xlsx', 'parquet']
export const isFileDriver = (driver: string): boolean => FILE_DRIVERS.includes(driver)

/** Whether a connection URL spells out a password (scheme://user:password@host) rather than naming a secret. */
export function serverHasPassword(server: string): boolean {
  const m = /^[a-z][a-z0-9+.-]*:\/\/[^/@\s:]*:([^@\s/]*)@/i.exec(server.trim())
  return !!m && m[1] !== '' && !m[1].startsWith('{{')
}

/** The password written in a connection URL, and the URL with `{{secret.<name>}}` in its place; null when none is written. */
export function moveServerPassword(server: string, name: string): { password: string; server: string } | null {
  if (!serverHasPassword(server)) return null
  const m = /^(\s*[a-z][a-z0-9+.-]*:\/\/[^/@\s:]*:)([^@\s/]*)(@.*)$/is.exec(server)
  if (!m) return null
  return { password: m[2], server: `${m[1]}{{secret.${name}}}${m[3]}` }
}

const URL_PARTS = /^(\s*[a-z][a-z0-9+.-]*:\/\/)([^/@\s]*@)?(.*)$/is

/** The user and password written in a connection URL's userinfo; null when the server is not a URL. */
export function serverCredentials(server: string): { user: string; password: string } | null {
  const m = URL_PARTS.exec(server)
  if (!m) return null
  const info = (m[2] ?? '').slice(0, -1)
  const i = info.indexOf(':')
  return i < 0 ? { user: info, password: '' } : { user: info.slice(0, i), password: info.slice(i + 1) }
}

/** The connection URL with the given user and password in place of its own; unchanged when it is not a URL. */
export function withServerCredentials(server: string, user: string, password: string): string {
  const m = URL_PARTS.exec(server)
  if (!m) return server
  const info = user || password ? user + (password ? ':' + password : '') + '@' : ''
  return m[1] + info + m[3]
}

/** Where a connection URL points: its host, port and database. */
export interface ServerTarget {
  host: string
  port: string
  database: string
}

/** The default port of each URL driver, shown as the Port box's placeholder. */
export const DEFAULT_PORTS: Record<string, string> = { postgres: '5432', mysql: '3306', mariadb: '3306' }

/** The index of the colon that starts a port in `hostport`, outside a `[::1]` address and a `{{template}}`; -1 when there is none. */
function portColon(hostport: string): number {
  let depth = 0
  let bracket = false
  let at = -1
  for (let i = 0; i < hostport.length; i++) {
    const c = hostport[i]
    if (hostport.startsWith('{{', i)) (depth++, i++)
    else if (hostport.startsWith('}}', i)) (depth = Math.max(0, depth - 1), i++)
    else if (depth === 0 && c === '[') bracket = true
    else if (depth === 0 && c === ']') bracket = false
    else if (depth === 0 && !bracket && c === ':') at = i
  }
  return at
}

/** Splits what follows `scheme://login@` into host:port, the path, and the query and fragment (kept as written). */
function splitRest(rest: string): { hostport: string; path: string; tail: string } {
  const cut = rest.search(/[?#]/)
  const tail = cut < 0 ? '' : rest.slice(cut)
  const body = cut < 0 ? rest : rest.slice(0, cut)
  const slash = body.indexOf('/')
  return slash < 0 ? { hostport: body, path: '', tail } : { hostport: body.slice(0, slash), path: body.slice(slash), tail }
}

/** The host, port and database of a connection URL; null when the server is not a URL. */
export function serverTarget(server: string): ServerTarget | null {
  const m = URL_PARTS.exec(server)
  if (!m) return null
  const { hostport, path } = splitRest(m[3])
  const i = portColon(hostport)
  return { host: i < 0 ? hostport : hostport.slice(0, i), port: i < 0 ? '' : hostport.slice(i + 1), database: path.replace(/^\//, '') }
}

/** The connection URL pointing at this host, port and database, its login, options and fragment left as they were; unchanged when it is not a URL. */
export function withServerTarget(server: string, t: ServerTarget): string {
  const m = URL_PARTS.exec(server)
  if (!m) return server
  const { tail } = splitRest(m[3])
  const host = t.host.trim()
  const port = t.port.trim()
  const db = t.database.trim().replace(/^\//, '')
  return m[1] + (m[2] ?? '') + host + (port ? ':' + port : '') + (db ? '/' + db : '') + tail
}

export interface ConnectionOption {
  name: string
  /** One line: what it does. */
  hint: string
  /** The values worth offering; empty for free text. */
  values?: string[]
}

/**
 * The options of a connection URL (the part after `?`) each database understands, the ones people reach for most
 * first. Mirrors the engine: PostgreSQL passes any other name to the server as a setting of the session; MySQL and
 * MariaDB take `tls` and refuse every other name; SQLite and the file drivers have no URL.
 */
export const CONNECTION_OPTIONS: Record<string, ConnectionOption[]> = {
  postgres: [
    { name: 'sslmode', hint: 'Whether the connection is encrypted and the certificate checked. Cloud databases usually want require or verify-full.', values: ['disable', 'allow', 'prefer', 'require', 'verify-ca', 'verify-full'] },
    { name: 'application_name', hint: 'The name the server shows for this connection in its activity list and logs.' },
    { name: 'search_path', hint: 'The schemas a table name is looked up in, in order: public by default.' },
    { name: 'statement_timeout', hint: 'Stops a statement that runs longer, in milliseconds (or with a unit: 5s).' },
    { name: 'TimeZone', hint: 'The zone timestamps are shown in, such as UTC or Europe/Berlin.' },
    { name: 'target_session_attrs', hint: 'Which server of a cluster to accept.', values: ['any', 'read-write', 'read-only', 'primary', 'standby', 'prefer-standby'] },
    { name: 'sslsni', hint: 'Send the host name during the TLS handshake: 1 (default) or 0 for a proxy that cannot take it.', values: ['1', '0'] },
  ],
  mysql: [{ name: 'tls', hint: 'Whether the connection is encrypted. true checks the certificate, skip-verify does not, preferred falls back to plain text.', values: ['true', 'skip-verify', 'preferred', 'false'] }],
  mariadb: [{ name: 'tls', hint: 'Whether the connection is encrypted. true checks the certificate, skip-verify does not, preferred falls back to plain text.', values: ['true', 'skip-verify', 'preferred', 'false'] }],
}

/** The names a driver's connection URL options can have, and whether any other name is refused when the query is sent. */
export const optionsOf = (driver: string): ConnectionOption[] => CONNECTION_OPTIONS[driver] ?? []
export const onlyKnownOptions = (driver: string): boolean => driver === 'mysql' || driver === 'mariadb'

const unescape = (t: string): string => {
  try {
    return decodeURIComponent(t)
  } catch {
    return t
  }
}

/** The options written after `?` in a connection URL; none when it has none or is not a URL. */
export function serverOptions(server: string): { Key: string; Value: string }[] {
  const m = URL_PARTS.exec(server)
  const q = m ? m[3].split('#')[0].split('?').slice(1).join('?') : ''
  if (!q) return []
  return q.split('&').filter(Boolean).map((pair) => {
    const i = pair.indexOf('=')
    return i < 0 ? { Key: unescape(pair), Value: '' } : { Key: unescape(pair.slice(0, i)), Value: unescape(pair.slice(i + 1)) }
  })
}

/** The connection URL with these options in place of its own, a template left as it is written; unchanged when it is not a URL. */
export function withServerOptions(server: string, options: { Key: string; Value: string }[]): string {
  const m = URL_PARTS.exec(server)
  if (!m) return server
  const rest = m[3]
  const hash = rest.indexOf('#')
  const tail = hash < 0 ? '' : rest.slice(hash)
  const path = (hash < 0 ? rest : rest.slice(0, hash)).split('?')[0]
  const enc = (t: string) => (t.includes('{{') ? t : encodeURIComponent(t))
  const pairs = options.filter((o) => o.Key.trim()).map((o) => (o.Value === '' ? enc(o.Key.trim()) : `${enc(o.Key.trim())}=${enc(o.Value)}`))
  return m[1] + (m[2] ?? '') + path + (pairs.length ? '?' + pairs.join('&') : '') + tail
}

/**
 * Why the User and Password boxes cannot write into the server field, or "" when they can.
 * Before: with a template server such as `{{env.database_url}}` both boxes took text, stored nothing and reset to
 * empty.
 */
export function credentialsBlocked(server: string): string {
  if (serverCredentials(server)) return ''
  const t = server.trim()
  if (t.includes('{{')) return `The login comes from ${t.length > 60 ? 'the server template' : t}. Edit that value in Environments.`
  return 'The server is not a connection URL (scheme://host), so there is no place for a login.'
}

/**
 * Moves each `{{expr}}` of a statement into the Values list and puts a placeholder in its place, so the value
 * travels apart from the statement. `$1, $2 …` drivers (PostgreSQL, SQLite and the file drivers) get the next
 * number; `?` drivers get a `?` and the value at that position. Returns null when there is nothing to move.
 * Before: `{{id}}` in a query was coloured as a template and then refused at send time as a dataset request error.
 */
export function moveTemplatesToValues(query: string, params: string[], driver: string): { query: string; params: string[] } | null {
  const numbered = driver === 'postgres' || driver === 'sqlite' || isFileDriver(driver)
  const values = [...params]
  let seen = 0 // `?` placeholders so far, written or moved
  let out = ''
  let quote = ''
  let moved = false
  for (let i = 0; i < query.length; i++) {
    const c = query[i]
    if (quote) {
      out += c
      if (c === quote) quote = ''
    } else if (c === "'" || c === '"') {
      quote = c
      out += c
    } else if (c === '{' && query[i + 1] === '{' && query.indexOf('}}', i) >= 0) {
      const end = query.indexOf('}}', i)
      const expr = query.slice(i, end + 2)
      if (numbered) {
        values.push(expr)
        out += '$' + values.length
      } else {
        values.splice(seen, 0, expr)
        seen++
        out += '?'
      }
      moved = true
      i = end + 1
    } else {
      if (c === '?' && !numbered) seen++
      out += c
    }
  }
  return moved ? { query: out, params: values } : null
}

/**
 * How many values a statement needs: the highest `$N` of a numbered placeholder, or the count of `?` for the drivers
 * that use it (SQLite and the file drivers take either, so the larger of the two). Quoted text, comments and
 * `{{templates}}` are not placeholders. PostgreSQL's `?` is an operator and is not counted.
 * Before: adding or removing a `$3` said nothing about the Values tab, and the mismatch showed as a driver error on send.
 */
export function placeholderCount(query: string, driver: string): number {
  const questions = driver !== 'postgres'
  let highest = 0
  let marks = 0
  let quote = ''
  for (let i = 0; i < query.length; i++) {
    const c = query[i]
    if (quote) {
      if (c === quote) quote = ''
    } else if (c === "'" || c === '"') quote = c
    else if (c === '-' && query[i + 1] === '-') i = query.indexOf('\n', i) < 0 ? query.length : query.indexOf('\n', i)
    else if (c === '/' && query[i + 1] === '*') i = query.indexOf('*/', i) < 0 ? query.length : query.indexOf('*/', i) + 1
    else if (c === '{' && query[i + 1] === '{' && query.indexOf('}}', i) >= 0) i = query.indexOf('}}', i) + 1
    else if (c === '$') {
      const m = /^\d+/.exec(query.slice(i + 1))
      if (m) {
        highest = Math.max(highest, Number(m[0]))
        i += m[0].length
      }
    } else if (c === '?' && questions) marks++
  }
  return Math.max(highest, marks)
}

/** What to say when the number of values is not the number of placeholders, and how many are missing; null when they agree. */
export function valuesNote(query: string, driver: string, values: number): { text: string; missing: number } | null {
  const need = placeholderCount(query, driver)
  if (need === values) return null
  const word = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`
  const text = `The query has ${word(need, 'placeholder')} and ${word(values, 'value')}.`
  return { text: need > values ? text : text + ' The extra values are sent and may be refused.', missing: Math.max(0, need - values) }
}
