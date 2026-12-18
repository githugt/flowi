import { describe, expect, it } from 'vitest'
import editor from './RequestEditor.svelte?raw'
import message from './MessageSections.svelte?raw'
import dataset from './DatasetSections.svelte?raw'

// Before: bearer tokens, header values, database passwords and broker credentials were plain text outside the
// secret field, so "Blur secrets" missed them and Basic wanted a base64 string written by hand.
describe('credential fields', () => {
  it('Given a bearer token or an Authorization header Then the field hides what is typed', () => {
    expect(editor).toMatch(/'Authorization header value'\}><TextInput mono secret value=\{view\.auth\.value\}/)
  })
  it('Given Basic Then it is the scheme with a user name and a password box, and the old header can be split into them', () => {
    expect(editor).toContain("pickAuth('scheme:basic')")
    expect(editor).toContain('Use user name and password boxes')
    expect(editor).toContain('function basicLogin(')
  })
  it('Given a broker credential or a database password Then it is a secret field', () => {
    expect(message).toContain('secret={sensitiveName(name)}')
    expect(dataset).toContain('<Field label="Password"><TextInput mono secret value={creds.password}')
  })
  it('Given a request with a default authentication Then the Auth tab says whether it is sent', () => {
    expect(editor).toContain("view.auth.default ? 'No auth of its own' : 'No auth'")
    expect(editor).toContain('view.auth.defaultNote ||')
  })
  it('Given a database request Then the Connection tab also lists the options of its connection URL, the known ones for its database to pick from', () => {
    expect(dataset).toContain('<KVRows rows={urlOptions')
    expect(dataset).toContain('suggestKeys={known.map((o) => o.name)}')
    expect(dataset).toContain('starters: known.map((o) => o.name)')
    expect(dataset).toContain('withServerOptions(b.Server, rows)')
  })
  it('Given a database request Then the Connection tab has Host, Port and Database boxes that write into the server URL', () => {
    expect(dataset).toContain('<Field label="Host">')
    expect(dataset).toContain('<Field label="Database">')
    expect(dataset).toContain('withServerTarget(b.Server')
  })
  it('Given a database request Then its tab is called Connection, as it holds the address and the login, while a message request keeps Credentials', () => {
    expect(editor).toContain("view.kind === 'dataset' && section === 'Connection'")
    expect(dataset).toContain("section === 'Connection'")
    expect(message).toContain("section === 'Credentials'")
  })
})
