// One colour for each request section, so a section is told apart by more than its grey icon: the open tab's line and icon, and the
// picture in the section's empty state, take it. Everything else in the panel stays grey.
// They are the icon colours of app.css (--ic-*; the --st-* label colours are too pale for a thin stroke), which have a light and a dark form, and are
// the spectrum of the loader on the send line. Red is left out: it means fail. That leaves seven hues for twenty-odd sections, so they are shared
// by family: sky for the values a request is built from, blue for what checks or inspects it, green for what it carries, teal for its shape,
// amber for what it keeps and shows, pink for who it is and how it connects, purple for what it takes out, runs and links to.
// Before: the sections people fill in had one and Hooks, Settings, Schema, Cookies, Docs, Code, Examples, Variables, Trace, Receive, Binding,
// Proto, Outcomes and Used by stayed grey, which read as the panels that did not matter.

const TONES: Record<string, string> = {
  Params: 'sky',
  Values: 'sky',
  Headers: 'blue',
  Assert: 'blue',
  Body: 'green',
  Message: 'green',
  Query: 'green',
  Auth: 'pink',
  Credentials: 'pink',
  Connection: 'pink',
  Extract: 'purple',
  // values the request is built from
  Variables: 'sky',
  Docs: 'amber',
  // what checks or inspects it
  Trace: 'blue',
  Code: 'blue',
  // what it carries, and its shape
  Receive: 'green',
  Schema: 'teal',
  Fuzz: 'blue',
  Proto: 'teal',
  Examples: 'amber',
  // who it is and how it connects
  Binding: 'pink',
  Settings: 'pink',
  Cookies: 'amber',
  // what it runs, takes out and links to
  Hooks: 'purple',
  Outcomes: 'purple',
  'Used by': 'purple',
}

/** The colour of a section as a CSS value (`var(--ic-teal)`), or undefined for a section that has none. */
export function sectionTone(section: string): string | undefined {
  const name = TONES[section]
  return name ? `var(--ic-${name})` : undefined
}
