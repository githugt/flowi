import { describe, expect, it } from 'vitest'
import { dockTabs } from './card'
import { serveCommand } from './cliline'
import ci from '../RunInCiDialog.svelte?raw'
import kafka from '../KafkaSchemaFields.svelte?raw'
import messages from '../MessageSections.svelte?raw'
import replayer from '../ReplayerScreen.svelte?raw'
import traffic from '../TrafficLog.svelte?raw'
import examples from '../ExampleEditor.svelte?raw'
import checks from '../ChecksScreen.svelte?raw'
import conformance from '../ConformanceNotes.svelte?raw'
import pane from '../ResponsePane.svelte?raw'
import dock from '../OutputDock.svelte?raw'
import datatab from '../DataTab.svelte?raw'
import envEditor from '../EnvEditor.svelte?raw'
import envSource from '../EnvSecretSource.svelte?raw'
import type { ReplayerView } from './types'

describe('Run in CI: flowi test', () => {
  it('Given the dialog Then it offers flowi test with its flags, the setup action and the exit codes', () => {
    expect(ci).toContain('CIService.PlanTest(env, o)')
    for (const part of ['--jobs', '--tag', '--skip-tag', '--validate-responses', '--fail-under', 'Exit codes', 'setup-flowi@master', 'merged reports']) expect(ci).toContain(part)
  })
})

describe('Kafka Schema Registry fields', () => {
  it('Given a Kafka request Then the Binding tab shows the form and keeps the generic table free of its keys', () => {
    expect(messages).toContain('<KafkaSchemaFields')
    expect(messages).toContain("registryKeys = ['value.format', 'value.subject', 'value.schema_id', 'value.message', 'registry.url', 'registry.username', 'registry.password']")
    expect(messages).toContain('putBinding([...managed, ...rows]')
  })
  it('Given the form Then the format select and the masked password come from Go', () => {
    expect(kafka).toContain('RequestService.KafkaSchemaForm(f)')
    expect(kafka).toContain('secret={f.secret || sensitiveName(f.key)}')
  })
})

describe('the replayer', () => {
  it('Given the Replayer screen Then it has a Strict switch that forwarding turns off, and the command carries it', () => {
    expect(replayer).toContain('form.strict')
    expect(replayer).toContain('!!form.forward')
    const f = { addr: '', latency: '', sequence: false, cors: false, strict: true, forward: '', forwardTo: '', forwardOnly: '', env: '', recordTo: '', recordFolder: '', recordHar: '', faultErrorPercent: '', faultStatus: '', faultDropPercent: '', faultJitter: '' } as ReplayerView['form']
    expect(serveCommand(f)).toContain('--strict')
    expect(serveCommand({ ...f, strict: false })).not.toContain('--strict')
  })
  it('Given a synthesized answer Then the traffic log labels it', () => {
    expect(traffic).toContain('t.synthesized')
    expect(traffic).toContain('synthesized')
  })
  it('Given the example editor Then contains, regex and JSONPath are offered and JSONPath reads the body', () => {
    for (const t of ['value="contains"', 'value="regex"', 'value="jsonpath"']) expect(examples).toContain(t)
    expect(examples).toContain("path: 'body'")
  })
})

describe('response conformance', () => {
  it('Given findings Then the response, the step data and the dock show them apart from the notes', () => {
    expect(conformance).toContain('Conformance with the API description')
    expect(pane).toContain('<ConformanceNotes findings={r.conformance}')
    expect(datatab).toContain('<ConformanceNotes')
    expect(dock).toContain('<ConformanceNotes')
  })
  it('Given a step with only a finding Then the dock still offers the problems tab', () => {
    const d = { kind: 'request', input: [], output: [], tests: [], messages: [], diags: [], conformance: [{}] }
    expect(dockTabs(d)).toEqual(['problems'])
  })
  it('Given the coverage screen Then undocumented statuses are shown', () => {
    expect(checks).toContain('coverage.undocumentedStatuses')
    expect(checks).toContain('op.undocumented')
  })
})

describe('secret providers', () => {
  it('Given a secret row Then it can name a provider from the personal list, and says where they are defined', () => {
    expect(envEditor).toContain('<EnvSecretSource')
    expect(envEditor).toContain('providers={view.providers')
    expect(envSource).toContain('Value comes from')
    expect(envSource).toContain("app.onMenu('settings')")
  })
  it('Given the form Then it cannot define a provider', () => {
    expect(envSource).not.toContain('SetUserSetting')
    expect(envSource).not.toContain('SettingsService')
  })
})
