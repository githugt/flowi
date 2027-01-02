// The window's one way to copy: the native clipboard first, the browser's second, and a toast that tells the truth.
import { Clipboard } from '@wailsio/runtime'
import { copyMessage, copyText, readClipboard } from './copy'
import { ui } from '$lib/app/ui.svelte'
import type { ToastAction } from './toastlist'

/**
 * Copies text. `what` completes the toast: "the body" gives "Copied the body". `saidOnSuccess` replaces the success
 * toast with the caller's own words (a failure keeps the usual one). `inPlace` is for a button that shows "Copied" on
 * itself (CopyButton): success is then only said to a screen reader, not in a toast far from the click; a failure
 * still gets its toast. `action` adds a button to the success toast. Returns whether it worked.
 */
export async function copy(text: string, what = '', saidOnSuccess = '', inPlace = false, action?: ToastAction): Promise<boolean> {
  const result = await copyText(text, [(t) => Clipboard.SetText(t), (t) => navigator.clipboard.writeText(t)])
  const message = copyMessage(what, result)
  if (result.ok && inPlace) ui.said = message.text
  else ui.toast(result.ok && saidOnSuccess ? saidOnSuccess : message.text, message.level, result.ok && action ? { action } : {})
  return result.ok
}

/** The clipboard's text, or null when the window may not read it. */
export function paste(): Promise<string | null> {
  return readClipboard([() => Clipboard.Text(), () => navigator.clipboard.readText()])
}
