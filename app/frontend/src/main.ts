import { mount } from 'svelte'
// Inter and JetBrains Mono ship inside the app (public/fonts-license.txt), so it looks the same on every system.
import '@fontsource-variable/inter/wght.css'
import '@fontsource-variable/jetbrains-mono/wght.css'
import './app.css'
import './toolkit.css'
import App from './App.svelte'
import { reportUnhandled, frontendReport, mayReport } from '$lib/app/errors'
import { SystemService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
import { ui } from '$lib/app/ui.svelte'
import { dropPointerFocusOnBlur } from '$lib/app/focusring'
import { installDropGuard } from '$lib/app/dropguard'
import { installPress } from '$lib/ui/press'
import { watchEdits } from '$lib/app/settleedits'
import { busy } from '$lib/app/busy.svelte'
import { keepsNativeMenu } from '$lib/menu/nativemenu'
import { markFrame } from '$lib/menu/ownframe'

// Calls to Go that nobody awaited still show their errors.
window.addEventListener('unhandledrejection', (e) => reportUnhandled(e.reason, (text, level) => ui.toast(text, level)))

// What the window catches also goes to the app's log, a few reports at most, so a crash leaves a trace.
let reported = 0
const toLog = (kind: 'error' | 'rejection', reason: unknown) => {
  const r = frontendReport(kind, reason)
  if (!r || !mayReport(reported)) return
  reported++
  void Promise.resolve(SystemService.ReportFrontendError(r.kind, r.message, r.stack)).catch(() => {})
}
window.addEventListener('unhandledrejection', (e) => toLog('rejection', e.reason))
window.addEventListener('error', (e) => toLog('error', e.error ?? e.message))

// A right-click that nothing in the app answers does not open the web view's own menu (Reload, Inspect Element). A field
// and a text selection keep it, for Copy and Paste.
window.addEventListener('contextmenu', (e) => {
  if (!keepsNativeMenu(e.target)) e.preventDefault()
})

// A clicked control does not come back from Alt+Tab wearing a focus ring.
dropPointerFocusOnBlur()

// What is typed in a field that writes when it is left is written before a shortcut acts on it (Ctrl+Enter, Ctrl+S).
watchEdits()

// A stray file dropped on the window does not take the webview away from the app.
installDropGuard(window)

// A call to Go that waits shows a thin bar, and after five seconds a notice (Busy.svelte).
busy.install(window)

// A key button stays down long enough to be seen, then springs back and rings (app.css).
installPress(window)

markFrame()
mount(App, { target: document.getElementById('app')! })
