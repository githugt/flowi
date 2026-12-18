import { describe, expect, it } from 'vitest'
import { credentialsBlocked, moveServerPassword, moveTemplatesToValues, onlyKnownOptions, optionsOf, placeholderCount, valuesNote, serverCredentials, serverHasPassword, serverOptions, serverTarget, withServerCredentials, withServerOptions, withServerTarget } from './dataset'

describe('serverHasPassword', () => {
  it('sees a password written into the URL', () => {
    expect(serverHasPassword('postgres://reader:hunter2@db.example.test:5432/app')).toBe(true)
  })
  it('accepts a password that is a secret reference', () => {
    expect(serverHasPassword('postgres://reader:{{secret.db_password}}@db.example.test/app')).toBe(false)
  })
  it('accepts a URL with no password, a template or a file', () => {
    expect(serverHasPassword('postgres://reader@db.example.test/app')).toBe(false)
    expect(serverHasPassword('{{env.database_url}}')).toBe(false)
    expect(serverHasPassword('shop.db')).toBe(false)
  })
})

describe('moveServerPassword', () => {
  it('replaces the written password with the secret and hands the password back as written', () => {
    expect(moveServerPassword('postgres://reader:p%40ss@host:5432/db?sslmode=disable', 'db_password')).toEqual({
      password: 'p%40ss',
      server: 'postgres://reader:{{secret.db_password}}@host:5432/db?sslmode=disable',
    })
  })
  it('leaves a URL without a written password alone', () => {
    expect(moveServerPassword('postgres://reader:{{secret.x}}@host/db', 'y')).toBeNull()
    expect(moveServerPassword('postgres://host/db', 'y')).toBeNull()
  })
})

describe('server credentials', () => {
  it('reads the user and password of a URL', () => {
    expect(serverCredentials('postgres://ada:{{secret.pw}}@host:5432/db')).toEqual({ user: 'ada', password: '{{secret.pw}}' })
    expect(serverCredentials('postgres://host/db')).toEqual({ user: '', password: '' })
    expect(serverCredentials('data.db')).toBeNull()
  })
  it('puts a user and password into a URL, and takes them out again', () => {
    expect(withServerCredentials('postgres://host:5432/db?x=1', 'ada', '{{secret.pw}}')).toBe('postgres://ada:{{secret.pw}}@host:5432/db?x=1')
    expect(withServerCredentials('postgres://old:pw@host/db', 'new', '')).toBe('postgres://new@host/db')
    expect(withServerCredentials('postgres://old:pw@host/db', '', '')).toBe('postgres://host/db')
  })
})

describe('serverHasPassword for an HTTP URL', () => {
  it('sees a password in a web address, and not one that names a secret', () => {
    // Before: only dataset connection strings showed a "Password in the file" sign; an HTTP URL showed a toast once.
    expect(serverHasPassword('https://ada:hunter2@api.example.com/pets')).toBe(true)
    expect(serverHasPassword('https://ada:{{secret.pw}}@api.example.com/pets')).toBe(false)
    expect(serverHasPassword('{{env.base_url}}/pets')).toBe(false)
  })
})

describe('credentialsBlocked', () => {
  it('allows the boxes only when the server is a connection URL', () => {
    expect(credentialsBlocked('postgres://host/db')).toBe('')
    expect(credentialsBlocked('{{env.database_url}}')).toContain('{{env.database_url}}')
    expect(credentialsBlocked('shop.db')).toContain('not a connection URL')
  })
})

describe('moveTemplatesToValues', () => {
  it('Given a template in a PostgreSQL query Then it becomes the next $n and a value', () => {
    expect(moveTemplatesToValues('SELECT * FROM t WHERE id = {{id}} AND n = $1', ['x'], 'postgres')).toEqual({ query: 'SELECT * FROM t WHERE id = $2 AND n = $1', params: ['x', '{{id}}'] })
  })
  it('Given templates in a ? driver Then each value goes to its position among the placeholders', () => {
    const got = moveTemplatesToValues('SELECT * FROM t WHERE a = ? AND b = {{b}} AND c = ?', ['A', 'C'], 'mysql')
    expect(got).toEqual({ query: 'SELECT * FROM t WHERE a = ? AND b = ? AND c = ?', params: ['A', '{{b}}', 'C'] })
  })
  it('Given a template inside a quoted string Then it is left as it is', () => {
    expect(moveTemplatesToValues("SELECT '{{x}}'", [], 'postgres')).toBeNull()
  })
  it('Given no template Then there is nothing to move', () => {
    expect(moveTemplatesToValues('SELECT 1', [], 'postgres')).toBeNull()
  })
})

describe('placeholderCount', () => {
  it('counts the highest numbered placeholder, however often one is used', () => {
    // Before: adding a $3 to the query said nothing about the Values tab.
    expect(placeholderCount('select * from t where a = $1 and b = $2 and c = $1', 'postgres')).toBe(2)
    expect(placeholderCount('select $3', 'postgres')).toBe(3)
  })
  it('counts question marks for the drivers that use them, but not for PostgreSQL', () => {
    expect(placeholderCount('select * from t where a = ? and b = ?', 'mysql')).toBe(2)
    expect(placeholderCount("select data ? 'k' from t", 'postgres')).toBe(0)
    expect(placeholderCount('select ?, $2', 'sqlite')).toBe(2)
  })
  it('skips quoted text, comments and templates', () => {
    expect(placeholderCount("select '?', \"$9\" from t -- ? $4\nwhere a = ? /* $7 */", 'mysql')).toBe(1)
    expect(placeholderCount('select {{x}}, ?', 'mysql')).toBe(1)
  })
})

describe('valuesNote', () => {
  it('is null when the counts agree', () => {
    expect(valuesNote('select ?', 'mysql', 1)).toBeNull()
  })
  it('says how many values are missing', () => {
    expect(valuesNote('select ?, ?, ?', 'mysql', 2)).toEqual({ text: 'The query has 3 placeholders and 2 values.', missing: 1 })
  })
  it('warns about extra values without offering to add any', () => {
    const n = valuesNote('select ?', 'mysql', 3)
    expect(n?.missing).toBe(0)
    expect(n?.text).toContain('The query has 1 placeholder and 3 values.')
  })
})

describe('connection options', () => {
  it('reads the options after the ? of a connection URL', () => {
    expect(serverOptions('postgres://u:p@db:5432/shop?sslmode=require&application_name=Flowi%20demo')).toEqual([
      { Key: 'sslmode', Value: 'require' },
      { Key: 'application_name', Value: 'Flowi demo' },
    ])
    expect(serverOptions('postgres://db/shop')).toEqual([])
    expect(serverOptions('shop.db')).toEqual([])
  })

  it('writes them back after the path, keeping the login, a template as it is written, and a fragment', () => {
    const rows = [{ Key: 'sslmode', Value: 'verify-full' }, { Key: 'application_name', Value: '{{env.app}}' }, { Key: 'search_path', Value: 'a b' }, { Key: '', Value: '' }]
    expect(withServerOptions('postgres://u:p@db/shop?old=1', rows)).toBe('postgres://u:p@db/shop?sslmode=verify-full&application_name={{env.app}}&search_path=a%20b')
    expect(withServerOptions('postgres://u:p@db/shop?old=1', [])).toBe('postgres://u:p@db/shop')
    expect(withServerOptions('shop.db', rows)).toBe('shop.db')
  })

  it('knows each database’s options, and that MySQL and MariaDB refuse every name but tls', () => {
    expect(optionsOf('postgres').map((o) => o.name)).toContain('sslmode')
    expect(optionsOf('mysql').map((o) => o.name)).toEqual(['tls'])
    expect(optionsOf('sqlite')).toEqual([])
    expect(onlyKnownOptions('mariadb')).toBe(true)
    expect(onlyKnownOptions('postgres')).toBe(false)
  })
})

describe('host, port and database', () => {
  it('reads them from a connection URL, however the login and options sit around them', () => {
    expect(serverTarget('postgres://app:pw@db.example:5432/shop?sslmode=require')).toEqual({ host: 'db.example', port: '5432', database: 'shop' })
    expect(serverTarget('mysql://db.example')).toEqual({ host: 'db.example', port: '', database: '' })
    expect(serverTarget('postgres://[::1]:5433/shop')).toEqual({ host: '[::1]', port: '5433', database: 'shop' })
    expect(serverTarget('postgres://{{env.db_host}}:{{env.db_port}}/shop')).toEqual({ host: '{{env.db_host}}', port: '{{env.db_port}}', database: 'shop' })
    expect(serverTarget('shop.db')).toBeNull()
  })

  it('writes them back, leaving the login, the options and the fragment alone', () => {
    const t = { host: 'new.example', port: '6432', database: 'orders' }
    expect(withServerTarget('postgres://app:pw@db.example:5432/shop?sslmode=require#x', t)).toBe('postgres://app:pw@new.example:6432/orders?sslmode=require#x')
    expect(withServerTarget('postgres://db.example/shop', { host: 'db.example', port: '', database: '' })).toBe('postgres://db.example')
    expect(withServerTarget('shop.db', t)).toBe('shop.db')
  })
})
