// "Go to" in Find anything: the window's own screens and panels as results, so typing "trash", "home", "settings" or
// "replayer" finds them and Enter opens them, and an empty box lists the main ones. They are not in Go's index (that holds
// what the workspace contains); they come from the list of screens (lib/app/screens), with the words people use for them.
// Before: Find anything searched the workspace only. Home, Settings, the Replayer, the Trash and the rest could be reached
// from the sidebar's tools or the `>` command list, but not by the box people open to find things.
import { collectionOfRow, pageNode } from '$lib/collection/collectionpage'
import { screens } from '$lib/app/screens'
import type { FindEntry, FindGroup } from './find'
import type { TreeNode } from '$lib/app/types'

interface Words {
  /** What it is, shown quietly under the name. */
  detail: string
  /** Other names for it: a query that matches one of them finds it. */
  also: string
  /** Listed when the box is empty. */
  featured?: boolean
}

/** The screens the window opens as tabs, in the order an empty box lists them (the featured ones first). */
const WORDS: Record<string, Words> = {
  'screen:home': { detail: 'What needs you, and what ran since you were last here', also: 'start page overview dashboard report needs you since last visit', featured: true },
  'screen:schedules': { detail: 'Flows that run on a timer, and how their last runs went', also: 'cron timer recurring jobs runner', featured: true },
  'screen:record': { detail: 'Records the calls your app makes to an API as requests', also: 'record capture proxy middleman har traffic intercept save calls' },
  'screen:replayer': { detail: 'Answers calls with saved responses, and the traffic log', also: 'traffic log mock server proxy replay recorded calls', featured: true },
  'screen:trash': { detail: 'Deleted requests, flows and drafts, to bring back', also: 'deleted removed bin restore recover undelete', featured: true },
  'screen:envmanage': { detail: 'Add, rename, colour and delete environments', also: 'environments variables staging production', featured: true },
  'screen:secrets': { detail: 'Passwords and keys kept in the vault', also: 'vault passwords keys tokens credentials', featured: true },
  'screen:settings': { detail: 'Appearance, defaults and behaviour', also: 'preferences options theme font appearance configuration', featured: true },
  'screen:manager': { detail: 'Open, add and remove collections', also: 'collections folders workspace projects' },
  'screen:import': { detail: 'Bring in OpenAPI, Postman, HAR, curl and more', also: 'openapi swagger postman bruno insomnia har curl spec' },
  'screen:envcompare': { detail: 'See what differs between two environments', also: 'environments diff difference compare variables' },
  'screen:checks': { detail: 'Which API operations your flows use, and what a changed description would break', also: 'checks coverage contract spec change drift quality' },
  'screen:destinations': { detail: 'Where the report of a run is sent: chat, PagerDuty, a webhook', also: 'destination notify notification alert report slack teams discord pagerduty opsgenie webhook incident' },
  'screen:workbench': { detail: 'Ask a saved response with SQL or JSONPath, join two, and see it as a table or chart', also: 'workbench query sql jsonpath join response table chart explore filter group data' },
  'screen:ledger': { detail: 'What flows created and did not remove, and removing it', also: 'ledger cleanup clean up leftovers created resources delete test data teardown' },
  'screen:webhooks': { detail: 'Send signed webhooks to your service, forged ones too, and check the ones it sends you', also: 'webhook github stripe standard webhooks hmac signature signing secret callback listener receive verify replay' },
  'screen:decoder': { detail: 'Paste a value and read it: times, Base64, JWTs, error codes', also: 'decode base64 jwt token epoch timestamp url encoding gzip hex status code' },
  'screen:har': { detail: 'Read the calls in a HAR file, in order and with their times', also: 'har viewer network trace waterfall timeline devtools support capture' },
  'screen:compare': { detail: 'Two sends, environments, runs or pasted texts side by side', also: 'compare diff difference side by side responses json text' },
  'screen:security': { detail: 'Try missing and altered tokens, another user, CORS, cookies, headers and leaks against your requests', also: 'security scan check probe auth authorization idor bola cors cookie header leak stack trace vulnerability' },
  'screen:tracing': { detail: 'Follow a call through your services', also: 'trace opentelemetry otel spans' },
  'screen:auths': { detail: 'Saved ways to sign in', also: 'authentication auth oauth bearer basic token login' },
  'screen:connections': { detail: 'Named services: write the address once, start requests with it', also: 'connection service base url server host database postgres endpoint' },
  'screen:database': { detail: 'Read the tables, columns and keys of a database a request or connection names', also: 'database browser table column schema sql postgres mysql mariadb sqlite foreign key rows' },
  'screen:blueprints': { detail: 'Starting points for new requests and flows', also: 'templates blueprint starter' },
  'screen:welcome': { detail: 'The first steps, and what Flowi does', also: 'getting started tutorial first steps' },
  'screen:about': { detail: 'The version and the licences', also: 'version licence license credits' },
  'screen:telemetry': { detail: 'What usage reporting sends, and the switch', also: 'usage analytics privacy reporting' },
}

/** The order of the featured ones in the empty box; Activity (a panel, not a screen) comes second. */
const LEAD = ['screen:home', 'action:activity', 'screen:schedules', 'screen:replayer', 'screen:trash', 'screen:envmanage', 'screen:secrets', 'action:review-changes', 'screen:settings']

const entry = (id: string, title: string, detail: string, also: string, icon: string, target: Pick<FindEntry, 'screen' | 'screenLabel' | 'action'>): FindEntry => ({
  id: `goto:${id}`,
  kind: 'goto',
  title,
  detail,
  icon,
  fields: also ? [{ label: 'Also called', text: also }] : [],
  ...target,
})

/**
 * Every screen and panel the window can go to, as entries of the Find box. A collection adds its overview page. "Review
 * changes" is the window's own `review-changes` action (it asks which collection when there are several), the one the command
 * list has, so the two stay one thing.
 */
export function gotoEntries(roots: TreeNode[] = []): FindEntry[] {
  const own = screens.map((s) => {
    const w = WORDS[s.id]
    return entry(s.id, s.title, w?.detail ?? '', w?.also ?? '', s.icon, { screen: s.id, screenLabel: s.title })
  })
  const panels = [
    entry('action:activity', 'Activity', 'What is running now, and what just finished', 'running live streams connections flows sends stop pause', 'bolt', { action: 'activity' }),
    entry('action:show-run-inspector', 'Run inspector', 'What the last run of the open flow did, step by step, against the last run that passed', 'run inspector flow run steps failed diff compare green last run debug', 'search', { action: 'show-run-inspector' }),
    entry('action:show-results', 'Results', 'What the open request\'s checks, extractions and outcomes do with its response', 'results checks extract extraction outcomes assert routes response', 'checks', { action: 'show-results' }),
    entry('action:review-changes', 'Review changes', 'What differs from the last commit, and what it affects', 'git diff uncommitted changed changes review commit', 'save', { action: 'review-changes' }),
    // The other ways to run the open flow. Before: "load" and "ci" found nothing here.
    entry('action:load-test', 'Load test', 'Run the open flow with many users at once', 'load performance stress benchmark users throughput', 'bolt', { action: 'load-test' }),
    entry('action:run-in-ci', 'Run in CI…', 'The command, the job file and the secrets a pipeline needs', 'ci pipeline github actions gitlab junit build automation', 'play', { action: 'run-in-ci' }),
    // Before: "help" found only the shortcuts, and nothing in the window led to the AI assistant support.
    entry('action:docs', 'Documentation', 'Help for variables, checks, flows and AI assistants (MCP). Opens in your browser', 'help docs manual guide how to mcp ai assistant claude agent skills', 'docs', { action: 'docs' }),
    entry('action:shortcuts', 'Keyboard shortcuts', 'The keys for the window, the tabs and the canvas', 'keys hotkeys help cheat sheet', 'search', { action: 'shortcuts' }),
  ]
  const collections = roots
    .filter((n) => n.kind === 'collection')
    .flatMap((n) => {
      const id = collectionOfRow(n)
      return [entry(`overview:${id}`, `Overview of ${n.label}`, 'Health, documents and what runs where', 'collection page', 'list', { screen: pageNode(id), screenLabel: n.label })]
    })
  return [...own, ...panels, ...collections]
}

/** What the empty box lists under "Go to": the main places, in a fixed order, each once. */
export function goToGroup(entries: FindEntry[]): FindGroup[] {
  const all = entries.filter((e) => e.kind === 'goto')
  const lead = LEAD.flatMap((id) => all.find((e) => e.id === `goto:${id}`) ?? [])
  const rest = all.filter((e) => e.screen && WORDS[e.screen]?.featured && !lead.includes(e))
  const hits = [...lead, ...rest].map((entry) => ({ entry, score: 0, title: [] as [number, number][] }))
  return hits.length ? [{ kind: 'goto', title: 'Go to', hits, more: 0 }] : []
}
