import { EnvironmentService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
import { askSecret } from './ask.svelte'
import { secretLike } from '$lib/settings/secretname'

// Before a request is written: each credential typed into it in plain is asked about, and kept as a secret unless the
// person says otherwise. False when a question was closed without an answer, and then nothing should be saved.
// Before: only a password in a database connection string was asked about; a typed token went into the file.
export async function settleRequestSecrets(node: string): Promise<boolean> {
  for (const p of (await RequestService.PlainSecrets(node)) ?? []) {
    const choice = await askSecret({ use: p.use, prefix: p.prefix, name: p.suggested, value: p.literal, plainIn: "the request's file" })
    if (!choice) return false
    if (choice.kind === 'plain' && choice.value === p.literal) continue
    await RequestService.ReplaceCredential(node, p.id, choice.kind === 'secret' ? `{{secret.${choice.name}}}` : choice.value)
  }
  return true
}

// The same for an environment's editor: a secret's typed value is asked about so it can go to other environments
// too, and a plain value that looks like a credential so it is not written into the file by accident.
export async function settleEnvironmentSecrets(node: string): Promise<boolean> {
  for (const p of (await EnvironmentService.PendingSecrets(node)) ?? []) {
    if (!p.secret && !p.looks && !secretLike(p.name, p.value)) continue
    const choice = await askSecret({ use: `variable ${p.name} of environment ${p.environment}`, name: p.name, fixedName: true, value: p.value, ownEnv: p.environment, plainIn: p.secret ? undefined : "the environment's file" })
    if (!choice) return false
    if (choice.kind === 'secret') await EnvironmentService.SetRowValue(node, p.name, true, choice.own ?? '')
    else if (choice.value !== p.value) await EnvironmentService.SetRowValue(node, p.name, p.secret, choice.value)
  }
  return true
}
