// The one way a screen asks about a credential: a secret (its name, and which environments get which value) or plain
// text. The dialog is SecretPicker, mounted once in Overlays.

export interface SecretAsk {
  /** Where the value is used, in words ("Header Authorization"); left out when it is not known. */
  use?: string
  /** What stands in front of the secret in the field, such as "Bearer ". */
  prefix?: string
  name: string
  /** The name cannot be changed: a variable of an environment, a secret whose value is replaced. */
  fixedName?: boolean
  /** What was typed, if anything was. */
  value?: string
  /** Where plain text would be saved; left out when the field cannot hold plain text. */
  plainIn?: string
  /** An environment whose value the caller saves with its own form: it is handed back, not stored here. */
  ownEnv?: string
  /** The environment the value is meant for, when it is not the one in use: it starts with a value. */
  forEnv?: string
  /** There is nothing to write a reference into, so at least one environment must get a value. */
  needsValue?: boolean
}

export type SecretChoice =
  | { kind: 'secret'; name: string; reference: string; own?: string; stored?: string[] }
  | { kind: 'plain'; value: string }

export type PendingAsk = SecretAsk & { done: (choice: SecretChoice | null) => void }

export const secretAsk = $state<{ current: PendingAsk | null }>({ current: null })

/** Opens the picker and answers with the choice made, or null when it was closed without one. */
export function askSecret(ask: SecretAsk): Promise<SecretChoice | null> {
  secretAsk.current?.done(null) // one question at a time
  return new Promise((resolve) => {
    secretAsk.current = {
      ...ask,
      done: (choice) => {
        secretAsk.current = null
        resolve(choice)
      },
    }
  })
}
