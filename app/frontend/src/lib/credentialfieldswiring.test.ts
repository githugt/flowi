import { describe, expect, it } from 'vitest'
import editor from '../RequestEditor.svelte?raw'
import message from '../MessageSections.svelte?raw'
import dataset from '../DatasetSections.svelte?raw'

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
})
