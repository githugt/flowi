// One colour for each tab of the response panel. The open tab's line takes it, as the request's section tabs do; the tabs behind stay plain, so the
// strip is quiet beside the answer. They are the icon colours of app.css (--ic-*), the spectrum of the loader on the send line, in its order across the
// strip: what came back is green, what was sent is blue, messages are teal, the timings amber, the network sky, what runs around it purple.
// Red is left out: it means fail.

const TONES: Record<string, string> = {
  received: 'green',
  sent: 'blue',
  messages: 'teal',
  timing: 'amber',
  network: 'sky',
  pipeline: 'purple',
}

/** The colour of a response tab as a CSS value (`var(--ic-green)`), or undefined for a tab that has none. */
export function responseTabTone(id: string): string | undefined {
  const name = TONES[id]
  return name ? `var(--ic-${name})` : undefined
}
