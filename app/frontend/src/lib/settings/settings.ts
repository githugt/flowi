import { contains } from '$lib/format/fold'

// How the Settings screen arranges settings.yaml: friendly sections and labels,
// as data. A setting no rule names lands in Advanced, so a new one is never lost.

export const SECTIONS = ['Appearance', 'Requests', 'Network', 'Flows and runs', 'Replayer and server', 'Privacy', 'Security', 'Advanced'] as const
export type Section = (typeof SECTIONS)[number]

// First match wins: exact names before the prefixes that would also take them.
const PLACES: [match: string, section: Section][] = [
  // The settings that decide how safely secrets and data are handled live together (lib/settings/posture.ts).
  ['ui.snippet_exclude_secrets', 'Security'],
  ['ui.hide_sensitive', 'Security'],
  ['datasets.allow_writes', 'Security'],
  ['datasets.allow_outside_collection', 'Security'],
  ['http.redirect_credentials', 'Security'],
  ['http.redirect_keep_headers', 'Security'],
  ['cookies.', 'Security'],
  ['secrets.', 'Security'],
  ['tls.', 'Security'],
  ['appearance.palette_file', 'Advanced'],
  ['appearance.', 'Appearance'],
  ['language', 'Appearance'],
  ['ui.', 'Appearance'],
  ['announcements_keys', 'Advanced'],
  ['announcements_dismissed', 'Advanced'],
  ['telemetry', 'Privacy'],
  ['announcements', 'Privacy'],
  ['timeout', 'Requests'],
  ['empty', 'Requests'],
  ['responses.', 'Requests'],
  ['schemas.', 'Requests'],
  ['requests.', 'Requests'],
  ['datasets.', 'Requests'],
  ['auth.', 'Requests'],
  ['names.', 'Requests'],
  ['defaults.', 'Requests'],
  ['retry.', 'Requests'],
  ['http.', 'Network'],
  ['proxy.', 'Network'],
  ['downloads.', 'Network'],
  ['hooks.', 'Flows and runs'],
  ['run.', 'Flows and runs'],
  ['serve.', 'Replayer and server'],
]

/** The section a setting is shown in. */
export function sectionOf(name: string): Section {
  return PLACES.find(([m]) => (m.endsWith('.') || m.endsWith('_') ? name.startsWith(m) : name === m || name.startsWith(m + '_')))?.[1] ?? 'Advanced'
}

const WORDS: Record<string, string> = {
  http: 'HTTP', url: 'URL', tls: 'TLS', ca: 'CA', ui: 'interface', otel: 'OpenTelemetry', id: 'ID', addr: 'address', max: 'maximum', valkey: 'Valkey',
}
// Where the words of the name do not say it well enough.
const LABELS: Record<string, string> = {
  empty: 'Empty values in headers and query',
  'appearance.font_size': 'Font size',
  'appearance.send_button': 'Send button colour',
  'appearance.density': 'Spacing',
  'appearance.view': 'View',
  'appearance.view_switch': 'Show the Simple | Advanced switch',
  'ui.default_section': 'Request section opened first',
  'ui.suggestions_max': 'Suggestions shown while typing',
  'ui.drafts_trash_after': 'Clean up Scratch automatically: move unused requests to the Trash after (days)',
  'ui.drafts_trash_over_enabled': 'Clean up Scratch automatically: move the oldest requests to the Trash when there are too many',
  'ui.drafts_trash_over': 'Clean up Scratch automatically: most requests to keep',
  'ui.trash_purge_after': 'Empty the Trash automatically: delete for good after (days)',
  'ui.snippet_exclude_secrets': 'Leave secrets out of code snippets',
  'ui.hide_sensitive': 'Blur secrets on screen',
  'schemas.infer': 'Learn schemas from sends',
  'datasets.allow_writes': 'Allow SQL that changes data',
  'datasets.allow_outside_collection': 'Allow SQL files outside the collection',
  'datasets.read_only': 'Never allow SQL that changes data',
  'cookies.storage': 'Where saved cookies are kept',
  'secrets.host_check': 'Check where secrets are sent',
  'secrets.allowed_hosts': 'Hosts allowed to receive secrets',
  'auth.default': 'Authentication used by default',
  'names.spaces': 'Allow spaces in names',
  telemetry: 'Usage reporting',
  telemetry_endpoint: 'Usage reporting address',
  announcements: 'Show announcements',
  announcements_url: 'Announcements feed',
  announcements_keys: 'Announcement signing keys',
  announcements_dismissed: 'Dismissed announcements',
  'defaults.environment': 'Environment selected at start',
}

/** A readable label for a setting: "http.follow_redirects" is "Follow redirects". */
export function labelOf(name: string): string {
  if (LABELS[name]) return LABELS[name]
  const last = name.slice(name.lastIndexOf('.') + 1)
  const words = last.split('_').map((w) => WORDS[w] ?? w)
  const text = words.join(' ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/**
 * The settings the person has changed from their defaults, for the "Modified" chip.
 * Before: there was no way to see which of the settings had been touched.
 */
export function modifiedFields<T extends { userSet: boolean }>(fields: T[]): T[] {
  return fields.filter((f) => f.userSet)
}

// Other words for a setting, found by the search box though neither its name nor its description says them. The names
// stay as they are: these are what a person types who calls it something else.
// Before: typing "vertical" or "horizontal" found nothing, so the request layout setting looked absent.
const ALSO: Record<string, string> = {
  'appearance.request_layout': 'vertical horizontal orientation split panes above below beside under side by side stack stacked',
}

/** Whether a setting matches what was typed in the search box. */
export function matches(f: { name: string; description: string }, query: string): boolean {
  const q = query.trim()
  return !q || [f.name, labelOf(f.name), f.description, ALSO[f.name] ?? ''].some((t) => contains(t, q))
}

/** The parts Appearance is read in, in order: the look, what the text and rows are like, and how the window behaves. */
export const APPEARANCE_GROUPS = ['Look', 'Layout and text', 'Behaviour'] as const
export type AppearanceGroup = (typeof APPEARANCE_GROUPS)[number]

const LOOK = ['appearance.theme', 'appearance.palette_file', 'appearance.accent', 'appearance.send_button', 'language']
const LAYOUT = ['appearance.request_layout', 'appearance.view', 'appearance.view_switch', 'appearance.density', 'appearance.font', 'appearance.mono_font', 'appearance.font_size']

/** Which part of Appearance a setting is in. Before: thirty rows ran on under one heading. */
export function appearanceGroup(name: string): AppearanceGroup {
  if (LOOK.includes(name)) return 'Look'
  if (LAYOUT.includes(name)) return 'Layout and text'
  return 'Behaviour'
}

/**
 * A description cut to its first sentence when what follows is long: the page reads as one line a setting, and "More" opens
 * the rest. Before: a theme's line named all eleven themes, and every row was a paragraph.
 */
export function shortDescription(text: string, limit = 120): { head: string; rest: string } {
  if (text.length <= limit) return { head: text, rest: '' }
  const end = text.search(/[.!?](\s|$)/)
  if (end < 0 || end + 1 >= text.length || end + 1 > limit * 1.6) return { head: text, rest: '' }
  return { head: text.slice(0, end + 1), rest: text.slice(end + 1).trim() }
}

/**
 * How many settings of a section the person has changed, for the number beside the section in the list. A URL colour counts in
 * Appearance, where it is shown.
 * Before: the list showed a count only while searching, so a changed setting in another section was out of sight.
 */
export function modifiedIn<T extends { name: string; userSet: boolean }>(fields: T[], section: Section): number {
  return fields.filter((f) => f.userSet && sectionOf(f.name) === section).length
}

/** Where a setting's value comes from: the built-in default, or the person's own choice (settings.yaml). */
export function layerOf(f: { userSet: boolean }): { id: 'you' | 'default'; label: string; title: string } {
  return f.userSet
    ? { id: 'you', label: 'You', title: 'You changed this one. Reset puts the built-in value back.' }
    : { id: 'default', label: 'Default', title: 'The built-in value. Collections, folders and requests can override some settings for themselves.' }
}
