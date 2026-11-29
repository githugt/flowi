// What a skip mark is called where it can be set. The mark is saved in the flow file, so it is not a choice for the next
// run only: a schedule, the CLI and CI read the same file and leave the step out too.
// Before: the tool read "Skip this step in the next runs", which sounded like a setting of this window.

/** The tooltip of the control that sets the mark. */
export const SKIP_TITLE = 'Skip in every run (saved in the flow, so schedules, the CLI and CI skip it too)'

/** The label of the menu item and the toolbar button. */
export const SKIP_LABEL = 'Skip in every run'
