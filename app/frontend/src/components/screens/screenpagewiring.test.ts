import { describe, expect, it } from 'vitest'
import page from '../display/ScreenPage.svelte?raw'
import tool from '../display/ToolPage.svelte?raw'

const plain = import.meta.glob('./{Blueprints,EnvCompare,Telemetry}Screen.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>
const tools = import.meta.glob('./{Auths,Changes,Checks,Connections,Destinations,Import,Ledger,Manager,Record,Replayer,Schedules,Secrets,Tracing,Trash,Workbench}Screen.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('ScreenPage', () => {
  it('fills the tab, scrolls by itself, and keeps its content to a width', () => {
    expect(page).toContain('position: absolute; inset: 0; overflow: auto')
    expect(page).toContain('style:max-width')
    expect(tool).toContain('position: absolute; inset: 0; overflow: auto')
    expect(tool).toContain('max-width')
  })

  it('is the page of the blueprints, environment comparison and telemetry screens', () => {
    // Before: each wrote `.page` with the same padding and its own max-width.
    expect(Object.keys(plain)).toHaveLength(3)
    for (const [path, text] of Object.entries(plain)) {
      expect(text, path).toContain('<ScreenPage')
      expect(text, path).not.toMatch(/^  \.page \{/m)
    }
  })

  it('has its tool form on every tool screen, with the screen colour and title', () => {
    // Before: the tool screens were plain pages of text and inputs, each with its own head.
    expect(Object.keys(tools)).toHaveLength(15)
    for (const [path, text] of Object.entries(tools)) {
      expect(text, path).toMatch(/<ToolPage title="[^"]+"[^>]*tone="var\(--/)
      expect(text, path).not.toMatch(/^  \.page \{/m)
    }
  })
})
