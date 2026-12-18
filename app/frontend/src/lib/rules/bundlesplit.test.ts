import { describe, expect, it } from 'vitest'
// @ts-ignore
import app from '../../App.svelte?raw'
// @ts-ignore
import config from '../../../vite.config.ts?raw'

describe('bundle split', () => {
  // Before: every editor and the code editor were in one 1.5 MB chunk that the build warned about on every run.
  it('reads each editor when a tab of its kind is opened, as the screens are', () => {
    for (const editor of ['FlowEditor', 'RequestEditor', 'HooksEditor', 'EnvEditor']) {
      expect(app).not.toMatch(new RegExp(`import ${editor} from`))
      expect(app).toContain(`import('./components/`)
      expect(app).toMatch(new RegExp(`import\\('\\./components/[a-z]+/${editor}\\.svelte'\\)`))
    }
  })

  it('keeps the code editor and the libraries in chunks of their own', () => {
    expect(config).toContain('name: "codemirror"')
    expect(config).toContain('name: "vendor"')
  })
})
