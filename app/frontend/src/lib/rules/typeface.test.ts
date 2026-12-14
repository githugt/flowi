import { describe, expect, it } from 'vitest'
import main from '../../main.ts?raw'
import pkg from '../../../package.json'
import licence from '../../../public/fonts-license.txt?raw'

// A stylesheet imported in a test is empty, so it is read as a file.
// @ts-ignore: the project has no Node typings
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
const css = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

describe('the typefaces of the app', () => {
  it('ship inside it and are the defaults', () => {
    // Before: each system chose its own, so Linux, macOS and Windows looked like three different apps.
    expect(main).toContain("import '@fontsource-variable/inter/wght.css'")
    expect(main).toContain("import '@fontsource-variable/jetbrains-mono/wght.css'")
    expect(css).toContain('--font: "Inter Variable",')
    expect(css).toContain('--mono: "JetBrains Mono Variable",')
  })

  it('are pinned to one version, with their licence beside them', () => {
    expect(pkg.dependencies['@fontsource-variable/inter']).toMatch(/^\d+\.\d+\.\d+$/)
    expect(pkg.dependencies['@fontsource-variable/jetbrains-mono']).toMatch(/^\d+\.\d+\.\d+$/)
    expect(licence).toContain('SIL OPEN FONT LICENSE')
    expect(licence).toContain('==== Inter ====')
    expect(licence).toContain('==== JetBrains Mono ====')
  })

  it('show what was typed, with no ligatures', () => {
    expect(css).toContain('font-variant-ligatures: none !important')
  })
})
