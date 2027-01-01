import { describe, expect, it } from 'vitest'

const sources = import.meta.glob('../../components/{screens/ManagerScreen,screens/HomeScreen,screens/WelcomeScreen,shell/Sidebar}.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('Open the example', () => {
  it('should open the example through the bridge and then choose the demo environment, from one helper', async () => {
    // Before: a new user had to find a server and a collection before any flow could run.
    const helper = (await import('$lib/home/example.ts?raw')).default as string

    expect(helper).toContain('ManagerService.OpenExample()')
    expect(helper).toContain("export const EXAMPLE_ENVIRONMENT = 'demo'")
    expect(helper).toContain('app.selectEnvironment(EXAMPLE_ENVIRONMENT)')
  })

  it.each(['screens/ManagerScreen', 'screens/HomeScreen', 'screens/WelcomeScreen', 'shell/Sidebar'])('should be offered on %s', async (name) => {
    // Before: only the Collections screen offered it, three screens down from where a first run starts.
    const source = sources[`../../components/${name}.svelte`]

    expect(source).toContain('tryExample')
  })

  it('should stay in the links at the foot of Home once there are collections', () => {
    // Before: Home offered it only while it was blank, so with collections of one's own it was not to be found there.
    const home = sources['../../components/screens/HomeScreen.svelte']

    const foot = home.slice(home.indexOf('<div class="foot">'), home.indexOf('</div>', home.indexOf('<div class="foot">')))

    expect(foot).toContain('onclick={() => void tryExample()}>Try the example</Button>')
  })

  it('should keep the Collections screen button primary and loading', async () => {
    const screen = (await import('../../components/screens/ManagerScreen.svelte?raw')).default as string

    expect(screen).toContain('<Button variant="primary" loading={busy === \'example\'}')
  })
})
