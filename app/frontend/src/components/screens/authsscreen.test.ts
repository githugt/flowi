import { describe, expect, it } from 'vitest'
import screen from './AuthsScreen.svelte?raw'

describe('Auths screen wiring', () => {
  it('should wait for each call and show how it went, keeping the typed name when making one fails', () => {
    // Before: saves were sent and forgotten: a refusal came as a notice elsewhere and the form was already cleared.
    expect(screen).toContain('reported(AuthsService.Create(into, name, scheme), ui.toast)')
    expect(screen).toContain('reported(AuthsService.Rename(a.key, name), ui.toast')
    expect(screen).toContain('reported(AuthsService.Delete(a.key), ui.toast')
    expect(screen.indexOf('reported(AuthsService.Create')).toBeLessThan(screen.indexOf("name = ''"))
  })

  it('should ask before closing or replacing a form that holds unsaved edits', () => {
    expect(screen).toContain('ui.unsaved(')
    expect(screen).toContain('authDirty(a, draft)')
    expect(screen).toContain('Unsaved changes')
  })

  it('should close the form once a save worked and keep it open when it did not', () => {
    // Before: Save wrote the file and left the form open, so it looked as if nothing had happened.
    expect(screen).toContain('if (await save(a)) opened = null')
    expect(screen).toContain('onclick={() => saveAndClose(a)}')
  })

  it('should ask about typed credentials and secrets with no value before it writes, and never put the value in the file', () => {
    // Before: a key typed into the API key's value was written into the file as it was, and a {{secret.x}} nobody had stored was saved without a word.
    expect(screen.indexOf('settleSecrets(a)')).toBeLessThan(screen.indexOf('AuthsService.Save(a.key'))
    expect(screen).toContain('AuthsService.Review(a.key')
    expect(screen).toContain('await askSecret(')
    expect(screen).toContain("draft.values[l.field] = choice.kind === 'secret' ? choice.reference : choice.value")
  })

  it('should show the type above the description, and no second name that could disagree with the header', () => {
    // Before: the form repeated the name, and its chip kept the stored type while the picker showed the one just chosen.
    const form = screen.slice(screen.indexOf('<div class="form">'))
    expect(form.indexOf('title="Type"')).toBeLessThan(form.indexOf('label="Description"'))
    expect(form).not.toContain('label="Name"')
    expect(screen).toContain('{#if opened !== a.key}<span class="shell-kind">')
  })

  it('should keep a menu out of a label, so picking an option closes it', () => {
    // Before: the Type picker stayed open after a pick: the click reached the wrapping <label>, which clicked the button again.
    const form = screen.slice(screen.indexOf('<div class="form">'))
    expect(form).not.toMatch(/<Field[^>]*><Dropdown/)
  })
  it('should show the example of what is sent from Go, following the unsaved form', () => {
    // Before: a sentence made in the front end said which header is added and never showed what was in it.
    expect(screen).toContain('AuthsService.Preview(scheme, values)')
    expect(screen).toContain('<AuthPreview {preview} />')
    expect(screen).not.toContain('authSummary')
  })
})
