import type { TabItem } from '../Tabs.svelte'

/**
 * The tabs of the flow's side panel. Settings holds the fields that change the selected step, so it exists only while
 * the flow is being edited; Data and Runs only read and are always there.
 */
export function settingsTabs(editing: boolean): TabItem[] {
  const read: TabItem[] = [
    { id: 'data', label: 'Data' },
    { id: 'runs', label: 'Runs' },
  ]
  return editing ? [{ id: 'settings', label: 'Settings' }, ...read] : read
}
