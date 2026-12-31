// The grid Go sends with the Secrets screen (vm.SecretGrid), worked out for a test from the list of secrets it names.
import type { SecretsView } from '$lib/app/types'

export function secretGrid(secrets: SecretsView['secrets']): Pick<SecretsView, 'environments' | 'rows' | 'declarable'> {
  const envs = [...new Set(secrets.map((s) => s.environment))]
  const names = [...new Set(secrets.map((s) => s.name))]
  return {
    environments: envs.map((name) => ({ name, colour: 'blue' })),
    rows: names.map((name) => ({
      name,
      cells: envs.map((e) => secrets.find((s) => s.name === name && s.environment === e)?.state ?? ''),
      usedBy: secrets.find((s) => s.name === name)?.usedBy ?? [],
    })),
    declarable: envs.length ? envs : ['local'],
  }
}
