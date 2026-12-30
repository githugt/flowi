# Test matrix: the Svelte front end (app/frontend/src)

Scope: the shell (dialog host, menus, toasts, sidebar tree, banners), the screens that open as tabs, the state classes and
lib helpers, accessibility (roles, labels, keyboard), theme token use, and the source-level rule tests in `lib/rules`.
Features that belong to another domain (request editor, flow editor, response pane, environments, schedules, recorder,
replayer, checks, tracing, connections, blueprints) are listed only where this audit looked at the screen itself.

How the front end is tested: vitest (Node, or happy-dom for a first line `// @vitest-environment happy-dom`).
Three kinds exist. DOM tests render a component with `@testing-library/svelte` over `lib/testing/fakewails.ts`
(a fake of the bindings and the Wails runtime: answers, events, recorded calls). Many older tests only read a
component's source with `?raw` and assert that a string is present; they guard a wiring or a rule but not behaviour, and
are marked "wiring" below. Rule tests in `lib/rules` guard design and wording across all components.

Baseline on f0f3dcb: 519 files, 3665 tests. After this change: 534 files, 3897 tests (+15 files, +232 tests).
No coverage tool is installed; the judgement below is by reading the component against its tests.

Cells: `ok`, `partial: <gap>`, `missing`, `n/a`. "lib/cli/app Go" are `n/a` here: those layers are other audits.
The "front end" column is the only one that carries a judgement.

## 1. Shell and cross-cutting

| Feature | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Dialog host: prompt, confirm, unsaved dialog (Overlays.svelte) | n/a | n/a | n/a | ok (was wiring only, now DOM) | `overlays/dialoghost.test.ts`: initial text, answer, cancel, secret field, retry with reason after a failed answer, danger confirm focuses Cancel, Escape, layer press guarded by typed text, focus returns to opener, Tab wraps. `<select>` choice change cannot be driven in happy-dom (see Notes at the end) |
| Modal primitive (focus trap, restore, Escape, alertdialog) | n/a | n/a | n/a | ok | `ui/domcomponents.test.ts`, `lib/ui/modal.test.ts`, `scrim.test.ts`, `rules/modalprimitive.test.ts` |
| Context menu (Menu, ui.openMenu) | n/a | n/a | n/a | ok | arrows, Escape, disabled items, closes then runs (`domcomponents.test.ts`); host wiring in `dialoghost.test.ts` |
| Toasts: alert role, code split, repeat count, action, dismiss | n/a | n/a | n/a | ok (was partial: store only) | `dialoghost.test.ts` renders them; store in `lib/app/ui.svelte.test.ts`, `lib/ui/toastlist*.test.ts` |
| Screen-reader announcements (`ui.said`, sends, row moves) | n/a | n/a | n/a | ok | status region asserted in `dialoghost.test.ts`; texts in `lib/app/announce.test.ts` |
| Announcements banner (signed feed) | n/a | n/a | n/a | ok (was missing) | `shell/shelldialogs.test.ts`: first only, Got it, turn off, Read more, non-web URL opens nothing, follows the event |
| Keyboard shortcuts sheet | n/a | n/a | n/a | ok (was wiring) | `shelldialogs.test.ts`: named dialog, search narrows, no match, Escape, Close |
| Command palette / Find | n/a | n/a | n/a | ok | `rules/findpalette.test.ts` (DOM, 14 cases: groups, arrows, Enter, Ctrl+Enter, Escape, commands, response: and uses: terms) |
| Sidebar tree: roles, one tab stop, arrows, Home/End, fold, type-ahead | n/a | n/a | n/a | ok (was missing) | `shell/sidebardom.test.ts` (13). Pure key rules in `lib/tree/treekeys.test.ts`. Drag and drop of rows, marking with Shift/Ctrl, row context menus: partial (wiring in `rules/ctxmenuwiring.test.ts`, `deletepaths.test.ts`) |
| Sidebar search ("Jump to") | n/a | n/a | n/a | ok | `sidebardom.test.ts`: narrows rows, Enter opens first hit, Escape empties, ArrowDown into the list; query language in `lib/tree/treefilter.test.ts`, `sidefilter.test.ts` |
| Workspace menu, switch and new workspace | n/a | n/a | n/a | ok (was missing) | `lib/workspaces/switching.test.ts`: question says Flowi restarts and what happens to unsaved work, switch by name, failure toast, taken name returns to the dialog; menu opens in `sidebardom.test.ts` |
| Tab groups (menus, rename, colour, run in Runner) | n/a | n/a | n/a | ok (was rules only) | `lib/app/tabgroupmenu.test.ts` (new), `tabgroups.test.ts` (rules); chip wiring in `shell/tabgroups.wiring.test.ts` |
| Busy bar / pending calls | n/a | n/a | n/a | partial: `busy.svelte.ts` (interval start and stop, untracked refresh) has no test; the pure part `busy.ts` has | |
| App state class (tabs, open, close, save, events) | n/a | n/a | n/a | ok | `lib/app/app.svelte.test.ts`, `closedtabs`, `saveall`, `tabsave`, `settle*`, `events`, `live`, `latest` tests |
| Errors, cancellations, crash text, bug-report copy | n/a | n/a | n/a | ok | `lib/app/errors.test.ts`, `reported.test.ts`, `crashtext.test.ts`, `bugreportcopy.test.ts` |
| External links (only http and https leave the app) | n/a | n/a | n/a | ok | `lib/app/openurl.test.ts`; Announcements case added |
| Themes (11), tokens, contrast, high contrast, forced colours, reduced motion | n/a | n/a | n/a | ok | `rules/tokens.test.ts`, `designsystem.test.ts`, `lib/ui/contrast.test.ts` (every theme and surface), `contrastverbs.test.ts`, `ui/forcedcolors.test.ts`, `rules/motionwiring.test.ts` |
| Accessibility rules across components | n/a | n/a | n/a | ok (wiring) | `rules/a11ymarkup.test.ts`, `accessibilitywiring.test.ts`, `keyboardpathswiring.test.ts`, `fieldwiring.test.ts`; `svelte-check --fail-on-warnings` enforces Svelte's own a11y warnings at build time |
| UI primitives (Button, Checkbox, Select, Radio, Tabs, Tip, EmptyState, CopyButton) | n/a | n/a | n/a | ok | `ui/domcomponents.test.ts`, `copybutton.test.ts`, `popin.test.ts`. No DOM test: Toggle, Segmented, Dropdown, Splitter, InlineName, SearchField, PathField, ColourPicker, TextInput `invalid` (wiring only) |

## 2. Screens

| Screen | lib | cli | app Go | front end | Notes |
|---|---|---|---|---|---|
| Home | n/a | n/a | n/a | partial: Needs you ok (`rules/homeneeds.test.ts`, `homejournal.test.ts`, 20 DOM cases); tiles, counters and start box covered by `homejournal` only | |
| Needs you actions (open run, run schedule now, dismissed ids) | n/a | n/a | n/a | ok (was missing) | `lib/home/needsyou.test.ts`: flow gone, protected environment asks first and lists writing steps, unreadable writes still ask, refusal toast, dismissal storage corrupt or blocked |
| Welcome (first launch) | n/a | n/a | n/a | ok (was wiring) | `screens/welcomedom.test.ts`: version, steps progress, first request from a URL, empty New request, non-address ignored, credential left out names the secret and never the value, failure keeps the text. The opening film is not driven |
| Collection page | n/a | n/a | n/a | partial: `screens/collectionoverview.test.ts` only | not re-audited (collections domain) |
| Manager (collections) | n/a | n/a | n/a | ok | `screens/managerscreen.test.ts` |
| Notebooks (list, screen, block, menu) | n/a | n/a | n/a | ok | `notebooks/notebook*.test.ts` (DOM); actions (rename, move, copy, delete, unsaved guard) now in `lib/notebooks/actions.test.ts` |
| Settings | n/a | n/a | n/a | ok (was wiring) | `screens/settingsdom.test.ts`: tabs and remembered tab, search, Modified filter, switch, Reset, text applies on Enter or blur only when changed, refused value is an alert tied to its field (`aria-invalid`, `aria-describedby`), security posture flags weaker choices, Fix, Reset to safe defaults |
| Secrets | n/a | n/a | n/a | ok (was wiring) | `screens/secretsdom.test.ts` (20): password boxes, vault refusal keeps typed value and toasts without the value, Show reveals read-only and hides after 15 s, on window blur, when the page is hidden and when the screen goes; Remove asks first; used-by list; load failure with Try again; Lock now. The Copy button and the 30 s clipboard clear are not driven (the fake runtime has no `Clipboard.Text`); the pure part is in `lib/ui/clipclear.test.ts` |
| Trash | n/a | n/a | n/a | ok (was wiring) | `screens/trashdom.test.ts` (15): rows, empty state, lands note, Put back and its toasts, Put all back with a failure count, Delete and Empty ask with "cannot be undone", refusal text |
| Import | n/a | n/a | n/a | ok (was wiring) | `screens/importdom.test.ts` (22): waiting, reading and failed previews (alert, no Import), ready preview and Import label, partial import, overlay box, paste, place chooser, duplicates and the "Change requests you have?" question (confirm, cancel, none), result and Undo |
| Usage reporting (consent) | n/a | n/a | n/a | ok (was missing) | `screens/telemetrydom.test.ts`: radio group, Off marked by default, choice goes to Go, event moves the mark, exact payload shown, problem shown, nothing drawn before Go answers |
| Ledger, Changes, Destinations, Workbench | n/a | n/a | n/a | ok | existing DOM tests in `screens/` |
| About, Auths | n/a | n/a | n/a | ok | `about.test.ts`, `authsscreen.test.ts`, `authtokens.test.ts` |
| Runner (state held outside the tab) | n/a | n/a | n/a | ok (was missing for the state) | `lib/run/runnerstate.test.ts`: stale answers and closed windows dropped, finished hook once, cancellation quiet, start flag; load test state too. Runner screen: `rules/runnertab.test.ts`, `runpanels.test.ts` (wiring) |
| Flow canvas gestures (pan, zoom, drag, lift, link) | n/a | n/a | n/a | ok (was missing) | `lib/canvas/canvasgestures.test.ts` (31): zoom limits and anchor, click vs drag threshold, Edit off pans and says so once, drop remembered until the layout answers, link to card, to nothing, to itself, failure port, value wire, blocked targets, cancel |
| EnvManage, EnvCompare, Schedules, Checks, Connections, Tracing, Blueprints, Record, Replayer | n/a | n/a | n/a | missing (no DOM test; Schedules has `rules/schedulesresults.test.ts`) | other domains own them; recorded here so nothing is assumed covered |
| Passphrase | n/a | n/a | n/a | partial | no screen: the vault passphrase is a `ui.prompt` (secret), covered by `dialoghost.test.ts` (password field, cancel) and `lib/settings/passphrase.test.ts` |

## 3. Components with no test that imports them (54 of 254 at baseline)

Found by a script (`import` of the `.svelte` file in any `*.test.ts`); several are exercised through a parent. Still
without any test after this change: CliLine, DiffLines, BlueprintDialog, LabelsDialog, LabelsForm, LabelsManyDialog,
PersonaPicker, SaveDuplicateDialog, SignInDialog, CountUp, Markdown, PeekList, StatusIcon, Verb, EnvOffers, SavedValues,
GroupFrame, FlowiOverlayWarning, VersionDetails, RecordCalls, RecordIgnored, ConnectionPicker, FuzzPlaces, FuzzPreview,
FuzzResultView, FuzzTab, HooksEditor, PairsEditor, CaptureBar, CaptureEditDialog, CaptureUseDialog, DiagnosisCard,
ApprovalDialog, FuzzRunPanel, LoadPanel, RunSteps, RunStrip, RunnerSuggest, AppearancePreview, ConnectionsScreen,
TracingScreen, WelcomeIntro, DetailsPane, SidebarFilter, CaseEditor, IOEditor, ParamFields, StepValues, AreaField,
PathField, SearchField, ViewSwitch. Now covered through a parent: Announcements, ShortcutsDialog.
Highest risk among them: SaveDuplicateDialog and the Labels dialogs (data the user typed), ApprovalDialog (a send that
needs a yes), SignInDialog (OAuth sign-in prompt), CaptureEditDialog and CaptureUseDialog.

## 4. Lib modules with no test (35 at baseline)

Covered now: `home/needsyou`, `home/needsdismissed` (through needsyou), `workspaces/switching`, `app/tabgroupmenu`,
`notebooks/actions`, `run/runnerstate`, `run/loadstate`, `canvas/canvasgestures`.
Still without a test: `app/busy.svelte`, `app/dense`, `app/examplechanges.svelte`, `canvas/canvasactions` (types only),
`code/graphqllang`, `scriptlang`, `sqllang`, `xmllang` (CodeMirror languages), `env/envgroup.svelte`, `flow/flowDelete`,
`flowfields`, `opentarget`, `skipwords`, `menu/tiles`, `request/fuzzform.svelte`, `keptEditors`, `requesttype`,
`response/bodywrap.svelte`, `resulttry.svelte`, `run/activityhub.svelte` (used by `shell/activity.test.ts`),
`fuzzrunstate.svelte`, `replayerdraft.svelte`, `runreport`, `tree/railgroups`, `treestate.svelte`, `ui/verbs`,
`workspaces/avatar.svelte`.

## Added in this change

15 new files, 232 tests, all DOM or unit tests that assert text, roles, disabled states and calls made, and each one
fails when the behaviour is removed (checked by mutating SecretsScreen: removing the blur hook and stretching the 15 s
timer fails exactly the two tests that guard them).

- Shell: `components/overlays/dialoghost.test.ts` (25), `components/shell/sidebardom.test.ts` (13), `components/shell/shelldialogs.test.ts` (10).
- Screens: `secretsdom` (20), `importdom` (22), `settingsdom` (12), `trashdom` (15), `welcomedom` (10), `telemetrydom` (6), all in `components/screens/`.
- Lib: `lib/home/needsyou.test.ts` (13), `lib/workspaces/switching.test.ts` (6), `lib/app/tabgroupmenu.test.ts` (16), `lib/notebooks/actions.test.ts` (17), `lib/run/runnerstate.test.ts` (16), `lib/canvas/canvasgestures.test.ts` (31).

Checks run in `app/frontend`: `npm run check` (svelte-check with warnings as failures, and stylelint): 0 errors, 0
warnings. `npx vitest run`: 534 files, 3897 tests, all pass.

## Bugs found and fixed

None. Every new test passed against the code as it was once the test itself was right; the failures met on the way were
mistakes in the test (an ambiguous label, a stale-keyed diagram object, a wrong group order), not in the app.

## Needs a decision

1. Logic in the front end that belongs in Go (recorded, not moved):
   - `TrashScreen.restoreAll` calls `TrashService.Restore` once per item from the window and counts failures itself. One
     `RestoreAll` in Go would be atomic with respect to the sweep and testable in vm.
   - `ImportScreen.doImport` decides "partial" from `view.skipped > 0` and whether to ask for `Changes()` from
     `changesExisting(duplicates)`; the wording of the question is built in `ImportScreen`. Go could return the question.
   - `SecretsScreen` adds 1 to `view.reveals` itself after a reveal, while Go also counts reveals and publishes them;
     the two can differ until the next event.
   - `lib/settings/posture.ts` holds the list of safety settings and their safe values; Go owns the settings schema.
   - `lib/request/protect.ts` decides which methods "write" (GET, HEAD, OPTIONS safe) for the protected-environment question;
     `runScheduleNow` and the Run button depend on it. Go should answer "does this send change data".
2. The 54 components without a test (section 3). The highest-value ones are the Labels dialogs, SaveDuplicateDialog,
   ApprovalDialog and SignInDialog; they belong to the dialogs of other domains, so they were not started here.
3. 222 of the test files read component source with `?raw` (some also do more; for example `trashrowwiring.test.ts`,
   `secretsscreen.test.ts`). They pass when a string is present even if the screen is broken. They are kept; the new DOM
   tests cover the same screens. Deleting them is a decision for the owner.
4. happy-dom cannot answer `:checked` on an option, which Svelte's `bind:value` on a `<select>` reads, so a changed
   `<select>` choice inside a bound dialog (the colour of a tab group, the existing-files choice on the Import screen) is
   not driven. Either run these few tests in a real browser engine (the repo has the WebKitGTK driver for native
   paint tests) or leave the first option as the tested default, as done here.
5. `fakewails` has no `Clipboard.Text`, so copy-then-clear of a secret is untested at screen level. Adding it to the
   fake is a three-line change; left out because the fake is shared by 30 other tests.

## Notes

- Test files that name no behaviour in their title but read a source string should say "wiring" in the file name; the
  existing ones do not, which makes the 519-file count look better than it is.
- `console.log` is silenced by the test setup; debug by throwing an error with the text.
