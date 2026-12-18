// One colour for each request section, so a section is told apart by more than its grey icon: the open tab's line and icon, and the
// picture in the section's empty state, take it. Everything else in the panel stays grey.
// They are the icon colours of app.css (--ic-*; the --st-* label colours are too pale for a thin stroke), which have a light and a dark form. Red, amber and green are left out: they already
// mean fail, warn and pass. That leaves five hues for twenty-odd sections, so they are shared by family: sky for the values a request
// is built from, blue for what checks or inspects it, teal for its content and shape, pink for who it is and how it connects, purple for
// what it takes out, runs and links to.
// Before: the sections people fill in had one and Hooks, Settings, Schema, Cookies, Docs, Code, Examples, Variables, Trace, Receive, Binding,
// Proto, Outcomes and Used by stayed grey, which read as the panels that did not matter.

const TONES: Record<string, string> = {
  Params: 'sky',
  Values: 'sky',
  Headers: 'blue',
  Assert: 'blue',
  Body: 'teal',
  Message: 'teal',
  Query: 'teal',
  Auth: 'pink',
  Credentials: 'pink',
  Connection: 'pink',
  Extract: 'purple',
  // values the request is built from
  Variables: 'sky',
  Docs: 'sky',
  // what checks or inspects it
  Trace: 'blue',
  Code: 'blue',
  // its content and shape
  Receive: 'teal',
  Schema: 'teal',
  Proto: 'teal',
  Examples: 'teal',
  // who it is and how it connects
  Binding: 'pink',
  Settings: 'pink',
  Cookies: 'pink',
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
