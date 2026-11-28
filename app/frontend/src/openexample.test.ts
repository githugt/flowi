import { describe, expect, it } from 'vitest'

describe('Open the example', () => {
  it('should open the example through the bridge and then choose the demo environment, from one helper', async () => {
    // Before: a new user had to find a server and a collection before any flow could run.
    const helper = (await import('./lib/example.ts?raw')).default as string

    expect(helper).toContain('ManagerService.OpenExample()')
    expect(helper).toContain("export const EXAMPLE_ENVIRONMENT = 'demo'")
    expect(helper).toContain('app.selectEnvironment(EXAMPLE_ENVIRONMENT)')
  })

  it.each(['ManagerScreen', 'HomeScreen', 'WelcomeScreen', 'Sidebar'])('should be offered on %s', async (name) => {
    // Before: only the Collections screen offered it, three screens down from where a first run starts.
    const source = (await import(`./${name}.svelte?raw`)).default as string

    expect(source).toContain('tryExample')
  })

  it('should keep the Collections screen button primary and loading', async () => {
    const screen = (await import('./ManagerScreen.svelte?raw')).default as string

    expect(screen).toContain('<Button variant="primary" loading={busy === \'example\'}')
  })
})
