// Reads app.css for the tests that hold its tokens to a contrast. A token with one definition for both schemes is written
// light-dark(light, dark); `darkSheet` and `lightSheet` are the sheet with each of those resolved to one side, so a test
// can read a scheme's colours as plain hex. The test runner leaves a ?raw CSS import empty, so the file is read from disk
// (the project has no Node typings).
// @ts-ignore
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }

export const sheet: string = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

/** The sheet with every light-dark(a, b) replaced by one of its two sides (nested parentheses allowed). */
export function resolveLightDark(css: string, side: 'light' | 'dark'): string {
  let out = ''
  let i = 0
  for (;;) {
    const at = css.indexOf('light-dark(', i)
    if (at < 0) return out + css.slice(i)
    out += css.slice(i, at)
    let depth = 1
    let j = at + 'light-dark('.length
    let comma = -1
    for (; j < css.length && depth > 0; j++) {
      if (css[j] === '(') depth++
      else if (css[j] === ')') depth--
      else if (css[j] === ',' && depth === 1 && comma < 0) comma = j
    }
    const light = css.slice(at + 'light-dark('.length, comma).trim()
    const dark = css.slice(comma + 1, j - 1).trim()
    out += side === 'light' ? light : dark
    i = j
  }
}

export const lightSheet: string = resolveLightDark(sheet, 'light')
export const darkSheet: string = resolveLightDark(sheet, 'dark')
